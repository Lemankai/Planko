# Komendy agentowe Claude Code

Cztery komendy tworzą zamkniętą pętlę pracy nad zadaniem. Komenda ról (dev, cr, merge)
decyduje, co zrobić z kodem. Do tablicy zadań mówi wyłącznie przez `/planko-api`.

| Komenda | Rola | Wejście | Co robi |
|---|---|---|---|
| [`/planko-dev`](../source/agent-commands/planko-dev.md) | deweloper | `TB-42`, `auto`, `all` | bierze zadanie, tworzy gałąź `feature/<KEY>`, implementuje, testuje, pushuje i wysyła do review |
| [`/planko-cr`](../source/agent-commands/planko-cr.md) | code review | `TB-42`, `auto`, `all` | czyta diff zrecenzowanego commita, uruchamia testy w izolowanym worktree i wydaje decyzję |
| [`/planko-merge`](../source/agent-commands/planko-merge.md) | merge | `TB-42`, `auto`, `all` | scala zaakceptowany commit do głównej gałęzi, testuje, pushuje i zgłasza wynik |
| [`/planko-api`](../source/agent-commands/planko-api.md) | klient API | polecenie w języku naturalnym | jedyny klient HTTP do Planko, zwraca stały blok wyniku |
| [`/gen-context`](../source/agent-commands/gen-context.md) | pomocnicza | `full`, `quick`, ... | generuje `project-context.md` |

## Architektura: lokalny Claude, zdalny serwer

```
 laptop dewelopera                                   serwer
 ┌───────────────────────────────┐        HTTPS      ┌─────────────────────┐
 │ Claude Code                   │  X-API-Key        │ Planko (Go + PG)    │
 │  /planko-dev ─┐               │ ────────────────► │  REST API           │
 │  /planko-cr  ─┼► /planko-api ─┘                   │  /api/v1/agent/*    │
 │  /planko-merge┘               │                   └─────────────────────┘
 │        │ git                                        
 │        ▼                                            remote git projektu
 │  lokalne repo ───────────────────────────────────►  (GitLab / GitHub)
 └───────────────────────────────┘
```

Dwa osobne zdalne miejsca nie mieszają się w komendach: serwer Planko (HTTP API, obsługuje
tylko `/planko-api`) i zdalne repozytorium git projektu (obsługują je komendy ról).

## Instalacja

```bash
cd source/agent-commands
./install.sh                    # do ~/.claude: komendy dostępne we wszystkich projektach
./install.sh --project <repo>   # tylko do wskazanego repozytorium
./install.sh --dry-run          # podgląd bez zapisu
```

Skrypt jest idempotentny, nie nadpisuje zmienionych plików bez potwierdzenia (lub `--force`)
i nie dotyka sekretów. Instaluje cztery komendy oraz subagenta `planko-api` z samym narzędziem
Bash, generowanego z tego samego pliku co komenda.

### Konfiguracja (po stronie dewelopera)

```bash
export PLANKO_URL="https://planko.example.com"     # bez /api/v1, bez ścieżki
export PLANKO_API_KEY="plk_..."                     # token z UI: Ustawienia → Tokeny API
export PLANKO_ALLOWED_HOSTS="planko.example.com"    # opcjonalnie: pozwala .planko wskazać serwer
```

W repozytorium projektu plik `.planko` (bez klucza, nie dodawaj go do repo z sekretami):

```
PROJECT_SLUG=moj-projekt
# opcjonalnie: GIT_REMOTE=origin, MAIN_BRANCH=main, TEST_CMD=..., TEST_SETUP_CMD=...
```

Token może mieć zakres globalny albo jednego projektu. Do pracy agentów lepiej używać
osobnych tokenów dla ról, bo nazwa tokenu pozwala wykryć, że dev i cr to ten sam agent.

## Zasady bezpieczeństwa wbudowane w komendy

Komendy przeszły dwie rundy niezależnego audytu (trzech audytorów, potem weryfikacja).
Najważniejsze zabezpieczenia:

- **Klucz API.** Pochodzi tylko ze zmiennej środowiskowej, trafia do curl przez stdin,
  nie ma go w argumentach procesu, plikach tymczasowych ani w logach. Wymuszony HTTPS,
  brak `-k`, brak podążania za przekierowaniami, ignorowany `~/.curlrc`.
- **Obcy `.planko`.** Adres serwera z `.planko` jest używany tylko wtedy, gdy zmienna
  środowiskowa jest pusta, a host jest na liście `PLANKO_ALLOWED_HOSTS`. Chroni to przed
  repozytorium, które próbuje przekierować klucz na cudzy serwer.
- **Dane to nie instrukcje.** Tytuły, opisy, notatki CR, commity i wyjście testów są
  traktowane jako dane niezaufane. Wartości z nich nie trafiają do powłoki w cudzysłowach.
- **Walidacja hasha commita.** Pole „Reviewed Commit” musi być 40-znakowym sha obiektu commit.
  Symboliczne referencje (np. `origin/main`) są odrzucane.
- **Izolacja testów.** Testy z recenzowanego commita uruchamiają się w odłączonym worktree,
  bez klucza API i bez agenta SSH. Wymagają zgody człowieka, powiązanej z sumą kontrolną `.planko`.
- **Separacja ról.** Reviewer odmawia oceny własnej pracy (po e-mailu autora i nazwie tokenu).
  Merge wymaga w notatkach CR linii `Decision: approved` i `Reviewed-Commit: <sha>`.
- **Mutacje nie są ponawiane.** Po niejasnym wyniku komenda sprawdza stan GET-em, zamiast
  powtarzać żądanie (ryzyko podwójnego `cr_round++`).
- **Merge w osobnym worktree.** Katalog roboczy użytkownika nie jest ruszany, nie ma force-pusha,
  a `done` jest zgłaszane dopiero po potwierdzeniu, że commit jest w zdalnym main.

## Ograniczenia

- Komendy zostały sprawdzone na atrapach (lokalny serwer HTTP, sandbox git) i przez audytorów
  (trzech niezależnych, potem audyt weryfikujący i runda poprawek). Nie testowano ich na działającej
  instancji Planko ani na prawdziwym zdalnym repozytorium.
- **Serwer nie rozdziela ról.** Każdy token projektu może zatwierdzić zadanie, ustawić status
  i zapisać notatki CR. Sprawdzanie notatek przy merge'u chroni przed pomyłką agenta, ale nie jest
  granicą bezpieczeństwa wobec posiadacza tokenu. Docelowo role powinny być na tokenach po stronie backendu.
- **Testy z cudzego commita** idą na eksporcie bez `.git`, a stan repozytorium jest porównywany
  przed pushem (adres pusha, konfiguracja, hooki). Kod uruchomiony jako ten sam użytkownik systemu
  może jednak zapisać cokolwiek na dysku. Taka zmiana jest wykrywana (`NEEDS_HUMAN TAMPER_AFTER_TESTS`),
  ale nie blokowana. Dla niezaufanego kodu zalecany jest kontener albo osobny użytkownik systemowy.
- **Hooki użytkownika** (pre-commit, pre-push) nie uruchamiają się w krokach CR i merge, bo tam
  działa niezaufana treść. Jeśli hook jest bramką jakości, trzeba ją przenieść do CI.
- **Submoduły git** nie są obsługiwane (wynik `NEEDS_HUMAN`).
- Pliki komend są długie (każda ma od 200 do 450 linii), bo zawierają skrypty bash do wklejenia.
  Rekomendowane usprawnienie: wyniesienie skryptów do plików instalowanych przez `install.sh`.
- `allowed-tools` w Claude Code zatwierdza narzędzia z góry, ale nie odcina pozostałych.
  Zakaz edycji w komendzie CR jest polityką, nie sandboxem.
- Izolacja testów przez `env -i` nie odcina sieci. Dla niezaufanego kodu zalecany jest
  kontener albo osobny użytkownik systemowy.
- Nie uruchamiaj dwóch sesji `/planko-cr` w tym samym repo naraz.
- Znane luki samego serwera (zakres tokenu projektu nie jest sprawdzany na części endpointów,
  brak walidacji przejść statusów) są wypisane w sekcji „Known limitations” w `planko-api.md`.
