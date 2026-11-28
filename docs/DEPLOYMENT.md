# Deploy bez przerwy w działaniu (blue-green)

Skrypt: [`source/deploy/deploy.sh`](../source/deploy/deploy.sh). Uruchamia się go jako użytkownik
aplikacji z katalogu repozytorium na serwerze.

```bash
./deploy/deploy.sh                 # wdroż master
./deploy/deploy.sh feature/xyz     # wdroż wskazaną gałąź
./deploy/deploy.sh --skip-tests    # pomiń testy (tylko awaryjnie)
./deploy/deploy.sh --rollback      # wróć do poprzedniej wersji
```

## Układ na serwerze

```
/opt/planko/
├── repo/        # klon repozytorium (deploy.sh robi tu fetch + reset --hard)
├── bin/         # planko-blue, planko-green: dwie binarki backendu
├── frontend/
│   ├── builds/  # 20260606-235548-3ad7e0f/ ... (3 ostatnie buildy)
│   └── current  # symlink na aktywny build
├── caddy/       # planko.caddy (snippet, w którym jest aktualny port upstreamu)
├── config/      # .env, .env.blue (PORT=...), .env.green (PORT=...)
├── backups/db/  # dzienne i tygodniowe dumpy
└── logs/        # deploy-<data>.log
```

Caddy importuje snippet z `/etc/caddy/sites/*.caddy`. W snippecie `/api/*` idzie przez
`reverse_proxy localhost:<port aktywnego slotu>`, a resztę obsługuje `file_server`
z `/opt/planko/frontend/current`.

## Przebieg deployu

```
 ruch ──► Caddy ──► [ aktywny slot: green ]        [ blue ] (wyłączony, własny port)
 
 1. git fetch + reset --hard origin/<gałąź>
 2. go build  ──► /opt/planko/bin/planko-blue          (nieaktywny slot)
 3. ng build  ──► frontend/builds/<data>-<commit>/     (jeszcze nie podpięty)
 4. go test ./...                                      (porażka = deploy przerwany)
 5. systemctl restart planko-blue   ← backend migruje bazę przy starcie
 6. healthcheck <port blue>/api/v1/health (30 × 1 s)         (porażka = blue zatrzymany, ruch dalej na green)
 7. sed na snippecie Caddy + systemctl reload caddy    ← od tej chwili ruch idzie na blue
 8. systemctl stop planko-green
 9. ln -sfn builds/<nowy> current                      ← przełączenie frontendu
10. sprzątanie starych buildów, publiczny healthcheck przez HTTPS
```

Kolejne wdrożenie jest lustrzane: celem staje się `green`.

## Dlaczego użytkownik nie widzi przerwy

- **Nowa wersja startuje obok starej.** Stary slot nie jest ruszany, dopóki nowy nie
  potwierdzi, że jest zdrowy.
- **Przełączenie to `reload`, nie `restart`.** Caddy przy przeładowaniu konfiguracji nie
  zrywa istniejących połączeń. Nowe żądania trafiają na nowy upstream.
- **Błędny deploy jest nieszkodliwy.** Błąd budowania, testy czerwone lub nieprzechodzący
  healthcheck kończą skrypt (`set -euo pipefail` + `die`), zanim ruch zostanie przełączony.
- **Frontend podmienia się jednym symlinkiem.** Nowe pliki są gotowe wcześniej, zanim
  zaczną być serwowane.

## Rollback

`--rollback` wykrywa aktywny slot po stanie usług systemd (nie po pliku Caddy), uruchamia
drugi slot z jego poprzednią binarką, czeka na healthcheck, przełącza Caddy, gasi bieżący slot
i przywraca poprzedni build frontendu (drugi od najnowszego). Jest to możliwe, bo binarka
poprzedniej wersji zostaje na dysku w `bin/`.

## Ograniczenia, o których trzeba pamiętać

- **Migracje bazy nie mają automatycznego cofania.** Backend migruje przy starcie
  (`golang-migrate`, tylko w przód). Przez krótką chwilę stary i nowy kod pracują na tej samej
  bazie, więc migracje muszą być zgodne wstecz (dodawanie kolumn i tabel dobrze, rename
  lub drop kolumny wymaga dwóch kroków). Rollback przywraca kod, nie schemat.
- **Podmiana symlinku `ln -sfn` nie jest ściśle atomowa** (kernel robi usunięcie i utworzenie).
  Okno jest rzędu mikrosekund, ale przy pełnej atomowości trzeba użyć `ln -sfn` do pliku
  tymczasowego i `mv -T`.
- **To wdrożenie na jednym serwerze.** Chroni przed przerwą przy aktualizacji aplikacji,
  nie przed awarią maszyny.
- **Żądania w locie na starym slocie.** Zatrzymanie starego slotu wysyła `SIGTERM`,
  a jednostka daje mu `TimeoutStopSec=20` na dokończenie pracy. Deploy nie sprawdza,
  czy wszystkie żądania zdążyły się zakończyć.

## Pozostałe elementy operacyjne

- **Backup:** [`source/deploy/backup-db.sh`](../source/deploy/backup-db.sh) robi `pg_dump | gzip`
  z rotacją (7 dziennych, 4 tygodniowe). Zalecany cron: `0 3 * * *`.
- **Jednostki systemd:** [`planko-blue.service`](../source/deploy/planko-blue.service) i
  [`planko-green.service`](../source/deploy/planko-green.service). Różnią się portem
  (z `.env.blue` / `.env.green`) i nazwą. Mają utwardzenie: `NoNewPrivileges`, `PrivateTmp`,
  `ProtectSystem=strict`, `ProtectHome`, logi do journald.
- **Caddy:** [`server/planko.caddy`](../server/planko.caddy): HTTPS, kompresja zstd/gzip,
  nagłówki bezpieczeństwa (HSTS, nosniff, X-Frame-Options), rotowany log dostępu.
- **Uprawnienia:** użytkownik aplikacji ma wąski wpis sudoers tylko do operacji na
  usługach `planko-*` i przeładowania Caddy (tworzony skryptem `create-app.sh`, który nie jest
  częścią tego repozytorium).
