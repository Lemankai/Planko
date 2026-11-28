# Przepływ pracy: agent → code review → merge

Planko modeluje pracę nad zadaniem jako maszynę stanów, po której poruszają się trzy role.
Każda rola to osobna sesja agenta Claude Code, która rozmawia z Planko przez REST API
(`X-API-Key`). Człowiek widzi te same dane w UI i może ingerować na każdym etapie.

## Maszyna stanów zadania

```
backlog ──► todo ──► in_progress ──► in_review ──► approved ──► done
                          ▲               │             │
                          └── changes_requested ◄───────┘
                              (cr-decision albo merge zablokowany)

dowolny status ──► cancelled
```

Skutki zmiany statusu liczone po stronie serwera:
- wejście w `in_review` zwiększa `cr_round` o 1,
- wyjście z `in_progress` zapisuje wpis czasu pracy (`source=auto_dev`),
- wyjście z `in_review` zapisuje czas review (`auto_cr`),
- wyjście z `approved` zapisuje czas merge'a (`auto_merge`).

Limit rund review ustawia się na projekt (`cr_round_limit`, domyślnie 5, 0 = bez limitu).
Po przekroczeniu API zwraca `422 CR_ROUND_LIMIT_EXCEEDED`, a pętla poprawek się zatrzymuje.

## Role

| Rola | Bierze zadania | Co robi | Wywołanie API |
|---|---|---|---|
| **dev** | `todo`, `changes_requested` (niezablokowane, wg priorytetu) | implementuje na gałęzi `feature/<PREFIX>-<nr>`, testuje | `submit-for-review` (wymaga commita w polu „Reviewed Commit”) |
| **cr** | `in_review` (najstarsze najpierw) | czyta diff z gita po hashu commita, ocenia | `cr-decision`: `approved` lub `changes_requested` + `cr_notes` |
| **merge** | `approved` | scala do głównej gałęzi, odpala testy | `merge-complete`: `done` albo `blocked_*` |

Wyniki `merge-complete`:

| Wynik | Skutek |
|---|---|
| `done` | zadanie zamknięte |
| `blocked_conflicts`, `blocked_tests` | `changes_requested`, `cr_round++`, opis w polu „Merge Issues” |
| `blocked_tamper` | z powrotem `in_review` (commit zmieniony po akceptacji), opis w „Merge Issues” |
| `blocked_push` | status bez zmian (`approved`), opis w „Merge Issues” |

Wymagane pola dodatkowe w projekcie: „Reviewed Commit”, „CR Notes”, „Merge Issues”.
Bez nich odpowiednie wywołania zwracają błąd 422.

## Komendy Claude Code w repozytorium

| Plik | Komenda | Zadanie |
|---|---|---|
| [`source/agent-commands/planko-dev.md`](../source/agent-commands/planko-dev.md) | `/planko-dev <TB-42 \| auto \| all>` | rola dev: wybór zadania, gałąź, implementacja, `submit-for-review`, pętla poprawek |
| [`source/agent-commands/gen-context.md`](../source/agent-commands/gen-context.md) | `/gen-context [full\|quick\|backend\|frontend]` | generuje `project-context.md`, czyli kontekst projektu dla człowieka i agenta |

`planko-dev` nigdy nie woła API bezpośrednio. Całą komunikację z tablicą deleguje do osobnej
komendy `/planko-api`. Dzięki temu logika kodowania jest oddzielona od protokołu tablicy.

Pozostałe komendy to [`planko-cr.md`](../source/agent-commands/planko-cr.md) (rola code review),
[`planko-merge.md`](../source/agent-commands/planko-merge.md) (rola merge) i
[`planko-api.md`](../source/agent-commands/planko-api.md) (klient API). Oryginały się nie zachowały,
więc napisano je od nowa i zweryfikowano z kodem backendu. Szczegóły, instalacja i zasady
bezpieczeństwa: [`AGENT-COMMANDS.md`](AGENT-COMMANDS.md).

## Dlaczego to ma sens

- Numer zadania wystarcza jako polecenie, bo kontekst siedzi w Planko, a nie w głowie człowieka.
- Review i merge są osobnymi rolami, więc nikt (żaden agent) nie akceptuje własnego kodu.
- Hash commita w „Reviewed Commit” pozwala wykryć zmianę kodu po akceptacji (`blocked_tamper`).
- Historia zmian z rozróżnieniem `api` / `user` daje pełny ślad audytowy.
