# Planko API — Instrukcja dla agenta AI

Ten dokument opisuje jak korzystać z REST API aplikacji Planko. Jesteś jego głównym klientem — API zostało zaprojektowane z myślą o agencie AI (uwierzytelnienie przez `X-API-Key`). Wszystkie informacje potrzebne do wykonania operacji znajdziesz tutaj; nie musisz sięgać po plik `swagger.yaml`.

---

## 1. Podstawy

**Base URL:** `http://localhost:8081/api/v1`

**Uwierzytelnienie (obowiązkowe na każdym endpoincie poza `/health` i `/auth/login`):**

```
X-API-Key: <klucz_z_env>
```

Klucz API jest statyczny i pochodzi z pliku `.env` backendu. Operacje wykonane z `X-API-Key` zapisują się w historii zmian z `changed_by=api` (alternatywa: JWT Bearer dla web UI, którego nie używasz).

**Content-Type:** wszystkie requesty z body wysyłaj jako `application/json`.

**Format ID:** wszędzie używamy UUID (string). Wyjątek: endpointy projektów akceptują też `slug`, a istnieje też endpoint pobierania taska po sekwencyjnym numerze.

---

## 2. Model danych — co z czym jest powiązane

Hierarchia jest prosta:

```
Project
├── Milestones        (kamienie milowe — grupują zadania w czasie)
├── Labels            (etykiety — kolorowe tagi do zadań)
├── CustomFields      (definicje pól dodatkowych dla tasków lub milestonów)
└── Tasks
    ├── parent_id     (zagnieżdżenie — taski mogą mieć podzadania)
    ├── milestone_id  (opcjonalne przypisanie do kamienia milowego)
    ├── labels        (wiele etykiet → relacja many-to-many)
    ├── dependencies  ("depends on" — graf zależności DAG, blokady)
    ├── custom_fields (wartości pól dodatkowych)
    └── history       (audit log, auto-generowany)
```

**Kluczowe enumy — używaj DOKŁADNIE tych wartości:**

| Pole | Dozwolone wartości |
|---|---|
| `Project.status` | `active`, `archived` |
| `Milestone.status` | `planned`, `in_progress`, `done`, `blocked`, `cancelled` |
| `Task.status` | `todo`, `in_progress`, `in_review`, `done`, `cancelled` |
| `Task.priority` | `urgent`, `high`, `medium`, `low`, `none` |
| `CustomField.field_type` | `text`, `number`, `date`, `select`, `multi_select`, `checkbox` |
| `CustomField.entity_type` | `task`, `milestone` |

---

## 3. Krytyczne reguły biznesowe

Te rzeczy zaoszczędzą Ci błędów 422:

1. **Archived project = read-only.** Każda próba modyfikacji (utworzenia/edycji/usunięcia taska, milestone'a, label, dodania zależności) w zarchiwizowanym projekcie zwraca `422 Unprocessable Entity`. Przed zapisem zweryfikuj `project.status === "active"`.
2. **Project name musi mieć ≥ 4 znaki**, prefix musi być unikalny w całym systemie (409 Conflict przy kolizji).
3. **Zależności (`/tasks/{id}/dependencies`)** mają trzy specyficzne błędy 422:
   - `SELF_DEPENDENCY` — task nie może zależeć od siebie samego
   - `CIRCULAR_DEPENDENCY` — nie wolno tworzyć cykli (A→B→A)
   - `PROJECT_ARCHIVED` — patrz reguła 1
   Już istniejąca zależność daje `409 Conflict`.
4. **Czyszczenie powiązań:** żeby usunąć `milestone_id`, `parent_id` lub `due_date` z taska/milestone'a, wyślij w PATCH `null` (nie pusty string, nie pomijaj pola).
5. **Custom fields są PER PROJECT.** Definicja pola istnieje tylko w obrębie projektu, w którym ją utworzono. Do nowego projektu możesz je skopiować przez `POST /projects/{id}/custom-fields/copy-from`.
6. **`PUT /labels` i `PUT /custom-fields` mają semantykę SET (zastępują całość)**, nie dodają. Wysłanie pustej listy oznacza „usuń wszystkie". Jeśli chcesz dodać jedną etykietę do istniejących, najpierw pobierz aktualne, dołącz nową, wyślij całość.
7. **Bulk endpointy są ograniczone do 100 elementów** i mogą zwrócić `207 Multi-Status` — wtedy część się powiodła, część nie. Iteruj po `results[]` i sprawdzaj `status` + `error` dla każdego elementu osobno.

---

## 4. Endpointy — pełna referencja

W przykładach poniżej `:varname` oznacza wartość do podstawienia. Nagłówek `X-API-Key` pomijam w przykładach dla zwięzłości — pamiętaj, że jest wymagany wszędzie poza `/health`.

### 4.1 Health & Auth

#### `GET /health`
Sprawdzenie czy backend żyje. Bez uwierzytelnienia.

#### `POST /auth/login`
Logowanie web UI — **agent tego nie używa**. Wymienione tylko dla kompletności.

---

### 4.2 Projects

#### `GET /projects?status=active`
Lista projektów. `status` opcjonalny: `active` lub `archived`. Bez parametru zwraca wszystkie.

#### `POST /projects`
Tworzy projekt.
```json
{
  "name": "Planko",        // wymagane, min. 4 znaki
  "prefix": "TB",          // wymagane, unikalne w systemie
  "description": "..."     // opcjonalne
}
```
Odpowiedź: `201` + obiekt `Project` z `id` (UUID), `slug`, `status: "active"`.

#### `GET /projects/:id`
Akceptuje UUID **lub** slug (np. `taskboard`).

#### `PATCH /projects/:id`
Edycja. Wszystkie pola opcjonalne.
```json
{
  "name": "Nowa nazwa",
  "description": "...",
  "status": "archived"     // tylko active|archived
}
```

#### `DELETE /projects/:id`
Soft-delete (archiwizacja). Nie usuwa danych, ustawia `status=archived`.

---

### 4.3 Milestones (kamienie milowe)

#### `GET /projects/:projectId/milestones`
Lista milestonów dla projektu, z licznikami postępu (`task_count`, `completed_task_count`).

#### `POST /projects/:projectId/milestones`
Tworzy kamień milowy.
```json
{
  "name": "MVP Release",           // wymagane
  "description": "...",            // opcjonalne
  "due_date": "2026-06-30T00:00:00Z"  // opcjonalne, ISO 8601
}
```
Odpowiedź: `201` + obiekt `Milestone`. Nowy milestone startuje ze statusem `planned`.

Błąd `422` jeśli projekt jest archived.

#### `GET /milestones/:id`
Szczegóły milestone'a z polami `task_count`, `completed_task_count`, `criteria`, `custom_fields[]`.

#### `PATCH /milestones/:id`
Edycja. Wszystkie pola opcjonalne.
```json
{
  "name": "...",
  "description": "...",
  "due_date": "2026-07-15T00:00:00Z",  // null = wyczyść
  "status": "in_progress",             // planned|in_progress|done|blocked|cancelled
  "sort_order": 1,
  "criteria": { ... }                   // dowolny obiekt z kryteriami akceptacji
}
```

#### `DELETE /milestones/:id`
Trwałe usunięcie. `422` jeśli projekt archived.

#### `PUT /milestones/:id/custom-fields`
Ustawia wszystkie wartości pól dodatkowych milestone'a (semantyka SET).
```json
[
  {"field_id": "uuid-pola-1", "value": "tekst"},
  {"field_id": "uuid-pola-2", "value": "42"}
]
```
Odpowiedź: `204 No Content`.

---

### 4.4 Tasks (zadania)

#### `GET /tasks?project_id=:uuid`
Lista zadań projektu. **`project_id` jest wymagany.** Pozostałe parametry query opcjonalne:

| Parametr | Opis |
|---|---|
| `status` | `todo`, `in_progress`, `in_review`, `done`, `cancelled` |
| `priority` | `urgent`, `high`, `medium`, `low`, `none` |
| `milestone_id` | UUID milestone'a |
| `parent_id` | UUID rodzica (do listowania podzadań) |
| `label_ids` | UUID-y oddzielone przecinkiem |
| `search` | Full-text search po `title` i `description` |
| `limit` | domyślnie 50, max 200 |
| `offset` | domyślnie 0 |

Każdy task w wyniku zawiera `labels[]`, `children_count`, `is_blocked`.

#### `POST /tasks`
Tworzy zadanie.
```json
{
  "project_id": "uuid-projektu",   // wymagane
  "title": "Implementuj endpoint X",  // wymagane
  "description": "...",
  "milestone_id": "uuid-milestone",   // opcjonalne
  "parent_id": "uuid-rodzica",        // opcjonalne (podzadanie)
  "priority": "high",                  // domyślnie "none"
  "status": "todo"                     // domyślnie "todo"
}
```
Odpowiedź: `201` + obiekt `Task` z `id` (UUID) i `task_number` (sekwencyjny, np. 42).

#### `GET /tasks/:id`
Pełne szczegóły taska — `TaskDetail`:
- `breadcrumbs[]` — ścieżka rodziców (do nawigacji w drzewie)
- `children[]` — bezpośrednie podzadania
- `children_count`
- `labels[]`
- `dependencies[]` — taski od których ten zależy
- `dependents[]` — taski które zależą od tego
- `custom_fields[]`
- `history[]`

#### `GET /projects/:projectId/tasks/:taskNumber`
Pobiera taska po **sekwencyjnym numerze** (np. `TB-42` → `taskNumber=42`). `projectId` może być UUID lub slug. Zwraca ten sam `TaskDetail` co `GET /tasks/:id`. Wygodne gdy znasz człowieczy identyfikator zamiast UUID.

#### `PATCH /tasks/:id`
Edycja. Wszystkie pola opcjonalne. Wyślij tylko to co zmieniasz.
```json
{
  "title": "...",
  "description": "...",
  "status": "in_progress",
  "priority": "urgent",
  "milestone_id": "uuid",      // null = wyczyść przypisanie
  "parent_id": "uuid",         // null = oderwij od rodzica
  "sort_order": 5
}
```

#### `DELETE /tasks/:id`
Trwałe usunięcie. `422` jeśli projekt archived.

#### `GET /tasks/:id/history`
Audit log w odwróconej chronologii. Każdy wpis: `field_name`, `old_value`, `new_value`, `changed_by` (`api` lub `user`), `created_at`.

#### `PUT /tasks/:id/labels`
Ustawia etykiety taska (semantyka SET — zastępuje wszystkie).
```json
{"label_ids": ["uuid-1", "uuid-2"]}
```
Pusta tablica = usuń wszystkie etykiety. Odpowiedź: `204`.

#### `PUT /tasks/:id/custom-fields`
Tak samo jak dla milestone'a — patrz 4.3.

---

### 4.5 Task Dependencies (zależności)

#### `POST /tasks/:id/dependencies`
Dodaje zależność: task `:id` **zależy od** taska o podanym `depends_on_id`.
```json
{"depends_on_id": "uuid-taska-blokujacego"}
```
Możliwe błędy:
- `409` — zależność już istnieje
- `422 SELF_DEPENDENCY` — `id` == `depends_on_id`
- `422 CIRCULAR_DEPENDENCY` — utworzyłbyś cykl
- `422 PROJECT_ARCHIVED`

#### `DELETE /tasks/:id/dependencies/:dependsOnID`
Usuwa konkretną zależność. Odpowiedź: `204`.

---

### 4.6 Labels (etykiety)

#### `GET /projects/:projectId/labels`
Lista etykiet projektu.

#### `POST /projects/:projectId/labels`
Tworzy etykietę.
```json
{
  "name": "bug",
  "color": "#e74c3c"     // hex
}
```

#### `GET /labels/:id`, `PATCH /labels/:id`, `DELETE /labels/:id`
Standardowe operacje na pojedynczej etykiecie. PATCH przyjmuje `name` i/lub `color`.

---

### 4.7 Custom Fields (pola dodatkowe)

#### `GET /projects/:projectId/custom-fields?entity_type=task`
Definicje pól w projekcie. `entity_type` opcjonalny: `task` lub `milestone`.

#### `POST /projects/:projectId/custom-fields`
Tworzy definicję pola.
```json
{
  "name": "Estymata (h)",
  "field_type": "number",       // text|markdown|number|range|select|multi_select
  "entity_type": "task",        // task|milestone
  "options": ["S","M","L"],     // wymagane dla select/multi_select — JSON array stringów, NIE obiekt
  "sort_order": 1
}
```

> **Uwaga dla `multi_select`:** wartości pola przekazujesz przez `PUT /tasks/:id/custom-fields` / `PUT /milestones/:id/custom-fields` jako string zawierający zserializowaną JSON-tablicę, np. `"[\"S\",\"M\"]"` (NIE jako natywną tablicę JSON i NIE jako CSV).

#### `POST /projects/:projectId/custom-fields/copy-from`
Kopiuje wszystkie definicje pól z innego projektu.
```json
{"source_project_id": "uuid-zrodlowego-projektu"}
```

#### `GET /custom-fields/:id`, `PATCH /custom-fields/:id`, `DELETE /custom-fields/:id`
Standardowo. DELETE jest soft-delete — istniejące wartości zostają zachowane ale ukryte.

**Nadawanie wartości:** używasz `PUT /tasks/:id/custom-fields` lub `PUT /milestones/:id/custom-fields` (4.4 / 4.3). Wartości zawsze przekazujesz jako string — backend zwaliduje typ zgodnie z definicją.

---

### 4.8 Bulk operations (operacje masowe)

#### `POST /tasks/bulk`
Tworzy do **100 tasków** w jednym requeście.
```json
{
  "tasks": [
    {"project_id": "uuid", "title": "Task 1", "priority": "high"},
    {"project_id": "uuid", "title": "Task 2"}
  ]
}
```

#### `PATCH /tasks/bulk`
Aktualizuje do 100 tasków. Każdy element MUSI mieć `id`.
```json
{
  "tasks": [
    {"id": "uuid-1", "status": "done"},
    {"id": "uuid-2", "priority": "urgent"}
  ]
}
```

**Format odpowiedzi (oba endpointy):**
- `200` — wszystko OK
- `207 Multi-Status` — częściowy sukces, MUSISZ sprawdzić każdy element osobno:

```json
{
  "results": [
    {"id": "uuid-1", "status": "ok", "task": {...}},
    {"id": "uuid-2", "status": "error", "error": {"code": "VALIDATION_ERROR", "message": "..."}}
  ]
}
```

---

## 5. Obsługa błędów

Wszystkie błędy mają jednolity format:
```json
{"error": {"code": "VALIDATION_ERROR", "message": "Czytelny opis"}}
```

| Kod HTTP | Co oznacza i co zrobić |
|---|---|
| `400` | Zły format requestu (np. niepoprawny JSON, brak wymaganego pola). Popraw payload. |
| `401` | Brak/zły `X-API-Key`. Sprawdź nagłówek. |
| `404` | Zasób nie istnieje. Zweryfikuj UUID. |
| `409` | Konflikt (np. zduplikowany prefix projektu, istniejąca zależność). |
| `422` | Walidacja semantyczna nie przeszła. Najczęstsze przyczyny: `PROJECT_ARCHIVED`, `SELF_DEPENDENCY`, `CIRCULAR_DEPENDENCY`, niedozwolony enum. Czytaj `error.code` i `error.message`. |
| `500` | Błąd serwera. Spróbuj ponownie raz, potem zgłoś użytkownikowi. |

**Strategia retry:** ponawiaj tylko `500` (raz, po krótkim opóźnieniu). Pozostałe kody to deterministyczne błędy — ponowienie nie pomoże, trzeba zmienić request.

---

## 6. Typowe scenariusze — gotowe przepisy

### Scenariusz A: Dodaj kamień milowy do projektu znanego po slugu

```
1. GET  /projects/taskboard                          → zapisz project.id, sprawdź status == "active"
2. POST /projects/{project.id}/milestones            → body: {"name": "...", "due_date": "..."}
3. (opcjonalnie) PUT /milestones/{id}/custom-fields  → ustaw wartości pól dodatkowych
```

### Scenariusz B: Dodaj task do milestone'a, z etykietami i zależnością

```
1. POST /tasks                          → body: {project_id, title, milestone_id, priority}
                                          zapisz nowy task.id
2. GET  /projects/{pid}/labels          → znajdź UUID-y etykiet po nazwie
3. PUT  /tasks/{task.id}/labels         → {"label_ids": [...]}
4. POST /tasks/{task.id}/dependencies   → {"depends_on_id": "uuid-blokera"}
```

### Scenariusz C: Rozbicie dużego zadania na podzadania (bulk)

```
1. GET  /tasks/{parentId}              → potwierdź że parent istnieje i pobierz project_id
2. POST /tasks/bulk                    → tasks[].parent_id = parentId, tasks[].project_id = ...
3. Sprawdź response: status 207 ? iteruj po results[] i raportuj błędy
```

### Scenariusz D: Zamknięcie milestone'a po ukończeniu wszystkich zadań

```
1. GET   /milestones/{id}                              → sprawdź task_count vs completed_task_count
2. Jeśli niedokończone:
   GET   /tasks?project_id={pid}&milestone_id={id}&status=todo  → wylistuj zaległości
3. Jeśli wszystkie done:
   PATCH /milestones/{id}                              → {"status": "done"}
```

### Scenariusz E: Znalezienie taska po human-friendly numerze (np. „TB-42")

```
GET /projects/taskboard/tasks/42   → zwraca pełny TaskDetail
```
Wygodniejsze niż listowanie i szukanie po `task_number` w wynikach.

---

## 7. Dobre praktyki dla agenta

1. **Zawsze pobieraj projekt na początku sesji** żeby zweryfikować `status` i mieć `id`/`slug` w pamięci.
2. **Używaj `task_number` w komunikacji z użytkownikiem** (np. „utworzyłem TB-15"), ale UUID w wywołaniach API.
3. **Przy PATCH wysyłaj tylko zmienione pola** — minimalizuje to ryzyko nadpisania czegoś przez przypadek i jest tańsze tokenowo.
4. **Przed dodaniem zależności sprawdź** czy nie tworzysz cyklu — pobierz `dependents[]` taska docelowego z `GET /tasks/:id` i upewnij się, że `id` źródłowego taska tam nie występuje.
5. **Sprawdzaj `is_blocked` na taskach** zanim oznaczysz je jako `in_progress` — jeśli `true`, prawdopodobnie ma niedokończone zależności i warto poinformować użytkownika.
6. **Dla operacji masowych zawsze używaj bulk endpointów**, nie pętli pojedynczych requestów. Jest szybciej i atomowo w sensie limitu rate.
7. **Po każdej istotnej zmianie statusu** rozważ pobranie `GET /tasks/:id/history` jeśli użytkownik pyta „co się stało" — historia jest auto-generowana.
8. **Daty wysyłaj w ISO 8601** z timezone (`2026-06-30T00:00:00Z`). Backend parsuje też daty bez czasu (`2026-06-30`), ale forma pełna jest bezpieczniejsza.

---

## 8. Szybka ściąga endpointów

```
Health & Auth
  GET    /health
  POST   /auth/login                                  (nie używane przez agenta)

Projects
  GET    /projects?status=                            lista
  POST   /projects                                    utwórz
  GET    /projects/:id                                szczegóły (UUID lub slug)
  PATCH  /projects/:id                                edytuj
  DELETE /projects/:id                                archiwizuj

Milestones
  GET    /projects/:pid/milestones                    lista
  POST   /projects/:pid/milestones                    utwórz
  GET    /milestones/:id                              szczegóły
  PATCH  /milestones/:id                              edytuj
  DELETE /milestones/:id                              usuń
  PUT    /milestones/:id/custom-fields                ustaw wartości CF

Tasks
  GET    /tasks?project_id=...                        lista z filtrami
  POST   /tasks                                       utwórz
  GET    /tasks/:id                                   szczegóły (TaskDetail)
  GET    /projects/:pid/tasks/:number                 po numerze sekwencyjnym
  PATCH  /tasks/:id                                   edytuj
  DELETE /tasks/:id                                   usuń
  GET    /tasks/:id/history                           audit log
  PUT    /tasks/:id/labels                            SET etykiet
  PUT    /tasks/:id/custom-fields                     SET wartości CF
  POST   /tasks/:id/dependencies                      dodaj zależność
  DELETE /tasks/:id/dependencies/:dependsOnId         usuń zależność

Bulk Tasks
  POST   /tasks/bulk                                  utwórz do 100
  PATCH  /tasks/bulk                                  edytuj do 100

Labels
  GET    /projects/:pid/labels
  POST   /projects/:pid/labels
  GET    /labels/:id
  PATCH  /labels/:id
  DELETE /labels/:id

Custom Fields
  GET    /projects/:pid/custom-fields?entity_type=
  POST   /projects/:pid/custom-fields
  POST   /projects/:pid/custom-fields/copy-from
  GET    /custom-fields/:id
  PATCH  /custom-fields/:id
  DELETE /custom-fields/:id
```