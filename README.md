# Planko

**Minimalistyczny, self-hosted system zadań zaprojektowany dla agenta AI.**
REST API jest głównym interfejsem, a webowe UI służy człowiekowi do przeglądu i kontroli.

Planko powstał, żeby **zautomatyzować pracę nad kilkoma projektami naraz**. Agent Claude
pobiera zadanie po numerze, implementuje je w repozytorium, wysyła do code review,
poprawia uwagi w pętli i oddaje do merge'a. Człowiek zatwierdza wynik i widzi całą historię.

Stan opisu: projekt był uruchomiony produkcyjnie na VPS-ie (Ubuntu, Caddy, PostgreSQL,
bez Dockera), a ten katalog jest jego archiwalną, pokazową kopią.

---

## Spis treści

1. [Po co powstał projekt](#po-co-powstał-projekt)
2. [Jak się z niego korzystało](#jak-się-z-niego-korzystało)
3. [Stos technologiczny i architektura](#stos-technologiczny-i-architektura)
4. [Deploy bez przerwy w działaniu](#deploy-bez-przerwy-w-działaniu)
5. [Zawartość katalogu](#zawartość-katalogu)
6. [Czego tu celowo nie ma](#czego-tu-celowo-nie-ma)

Dokumenty szczegółowe:
- [`docs/WORKFLOW.md`](docs/WORKFLOW.md): pętla agent → code review → merge i maszyna stanów zadania
- [`docs/AGENT-COMMANDS.md`](docs/AGENT-COMMANDS.md): komendy `/planko-dev`, `/planko-cr`, `/planko-merge`, `/planko-api`, instalacja i bezpieczeństwo
- [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md): blue-green krok po kroku, rollback, ograniczenia

---

## Po co powstał projekt

Przy kilku równoległych projektach najwięcej czasu pochłaniają powtarzalne rzeczy:
przepisywanie zadań, przełączanie kontekstu, ręczny code review, pilnowanie, co jest
w jakim stanie. Planko ogranicza ten koszt na trzy sposoby:

- **Zadanie ma numer.** Agentowi wystarczy powiedzieć `TB-42`. Resztę (opis, pola dodatkowe,
  zależności, uwagi z poprzedniego review) pobiera sam z API.
- **Agent ma własny, atomowy interfejs.** Endpointy `/agent/...` wykonują całe przejścia
  (`submit-for-review`, `cr-decision`, `merge-complete`) w jednej operacji, razem z liczeniem
  rund CR, czasu pracy i wpisem do historii.
- **Wszystko jest audytowalne.** Każda zmiana zapisuje, kto ją zrobił (`api` czy `user`),
  więc widać, co zrobił agent, a co człowiek.

Projekt jest jednoosobowy (brak multi-tenancy i rejestracji), ma jednego administratora
i tokeny API dla agentów (globalne albo ograniczone do jednego projektu).

## Jak się z niego korzystało

1. W UI (albo przez API) zakładasz **projekt** z 2-3-literowym prefiksem, np. `TB`.
   Zadania dostają numery `TB-1`, `TB-2` i tak dalej.
2. Dodajesz zadania, etykiety, kamienie milowe i zależności (graf DAG, bez cykli).
3. W repozytorium, nad którym pracujesz, umieszczasz plik `.planko` z `PROJECT_SLUG=<slug>`.
4. Odpalasz w Claude Code komendę:

   ```
   /planko-dev TB-42        # konkretne zadanie
   /planko-dev auto         # najwyższy priorytet z listy todo
   /planko-dev all          # wszystkie zadania todo po kolei
   ```

5. Agent tworzy gałąź `feature/TB-42`, ustawia status `in_progress`, implementuje zmianę,
   uruchamia testy projektu i wysyła zadanie do review (`submit-for-review`, razem z hashem commita).
6. Druga rola (agent code review) pobiera zadania `in_review`, ocenia diff z gita
   i wydaje decyzję: `approved` albo `changes_requested` z notatkami.
7. Przy `changes_requested` agent deweloperski wraca do kodu, czyta pole „CR Notes”
   i poprawia. Licznik rund (`cr_round`) rośnie, a limit na projekt (domyślnie 5)
   zatrzymuje nieskończoną pętlę.
8. Po akceptacji trzecia rola robi merge i zgłasza wynik (`merge-complete`):
   `done` albo jedna z blokad (konflikty, testy, naruszenie commita, push).

Pełny opis przepływu i statusów jest w [`docs/WORKFLOW.md`](docs/WORKFLOW.md).

## Stos technologiczny i architektura

| Warstwa | Technologia |
|---|---|
| Backend | Go 1.26, router `chi`, `pgx/v5` + `sqlx`, `golang-migrate`, JWT (HS256), Swagger (`swaggo`) |
| Frontend | Angular 20 (standalone, signals), PrimeNG 20, `ngx-markdown`, `diff2html` do podglądu diffów |
| Baza | PostgreSQL 17 (15 tabel, 12 migracji tylko do przodu) |
| Serwer WWW | Caddy 2 (automatyczne HTTPS z Let's Encrypt, kompresja, nagłówki bezpieczeństwa) |
| Uruchamianie | systemd (dwie jednostki: `planko-blue`, `planko-green`), bez Dockera na produkcji |

Backend ma układ Clean Architecture: `handler → service → repository`, a model domenowy
i interfejsy portów leżą osobno. Handler nigdy nie importuje repozytorium. Logika biznesowa
(maszyna stanów, liczenie czasu, historia zmian) jest w warstwie `service`.

Uwierzytelnianie ma dwie ścieżki sprawdzane po kolei: `X-API-Key` (token w bazie,
porównywany po haszu SHA-256) i `Authorization: Bearer <jwt>` dla UI.

## Deploy bez przerwy w działaniu

Zastosowana technika to **blue-green deployment** na jednym serwerze, bez kontenerów.

W skrócie:

- Backend ma dwa sloty, `blue` i `green`, każdy jako osobna usługa systemd na własnym porcie.
  W danym momencie ruch obsługuje tylko jeden.
- Deploy buduje i uruchamia **nieaktywny** slot obok działającego. Użytkownicy cały czas
  korzystają ze starej wersji.
- Nowy slot musi przejść healthcheck (`GET /api/v1/health`, do 30 prób co sekundę).
  Jeśli nie przejdzie, jest zatrzymywany, a stary slot dalej obsługuje ruch. Awaria deployu
  nie jest więc awarią produkcji.
- Dopiero potem Caddy dostaje nowy upstream i robi **łagodny `reload`**
  (nowe połączenia idą na nowy slot, trwające kończą się na starym), a stary slot jest gaszony.
- Frontend to pliki statyczne. Każdy build ląduje w osobnym katalogu
  `builds/<data>-<commit>`, a produkcję wskazuje symlink `current`. Przełączenie to jedno
  podmienienie symlinku. Trzy ostatnie buildy zostają, więc rollback frontendu jest natychmiastowy.
- `./deploy/deploy.sh --rollback` uruchamia poprzedni slot i poprzedni build frontendu.

Szczegóły, diagram i ograniczenia (m.in. migracje bazy przy starcie): [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md).

## Zawartość katalogu

```
planko/
├── README.md                  # ten plik
├── docs/
│   ├── WORKFLOW.md            # pętla agent → CR → merge, statusy zadań
│   └── DEPLOYMENT.md          # blue-green: jak działa i jak się z tego korzysta
├── server/
│   └── planko.caddy           # produkcyjna konfiguracja Caddy (snippet per aplikacja)
└── source/                    # kopia repozytorium z produkcji (commit 3ad7e0f)
    ├── backend/               # Go: cmd/server, internal/*, migrations/, swagger
    ├── frontend/              # Angular 20
    ├── deploy/                # deploy.sh (blue-green), backup-db.sh, jednostki systemd
    ├── agent-commands/        # komendy Claude Code: planko-dev/-cr/-merge/-api, gen-context, install.sh
    ├── PLANKO_AGENT_API.md    # kompletna instrukcja API dla agenta AI
    ├── project-context.md     # wygenerowany kontekst projektu (tabele, endpointy, reguły)
    ├── CLAUDE.md              # instrukcje dla agenta pracującego nad samym Planko
    ├── docker-compose*.yml    # środowisko deweloperskie (Docker)
    └── ...
```

Uwaga: `source/deploy.sh` w korzeniu oraz `source/taskboard` to starsza, dockerowa ścieżka
(środowisko deweloperskie). Produkcyjny deploy to `source/deploy/deploy.sh`.

## Czego tu celowo nie ma

- **Sekretów.** Plik `.env`, tokeny GitLaba, hasło bazy i `JWT_SECRET` żyją tylko na serwerze.
  Kopia powstała z `git archive`, więc nie zawiera katalogu `.git` (w produkcyjnym klonie
  token siedział w adresie `origin`). W repozytorium jest tylko `.env.example`.
- **Danych z bazy.** Nie ma dumpów ani zawartości produkcyjnej.
- **Oryginalnych komend `/planko-api`, code review i merge.** Nie zachowały się ani na serwerze,
  ani na komputerze autora. Zostały napisane od nowa na podstawie kodu backendu i przeszły
  niezależny audyt (zob. [`docs/AGENT-COMMANDS.md`](docs/AGENT-COMMANDS.md)). Nie były testowane
  na działającej instancji Planko.
