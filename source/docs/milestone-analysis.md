# Analiza encji Milestone — Planko

> Wygenerowano: 2026-05-20
> Cel: pełna mapa struktury, relacji i metod encji Milestone — czytelna dla człowieka i LLM

---

## Spis treści

1. [Model danych](#1-model-danych)
2. [Relacje](#2-relacje)
3. [Backend — warstwy](#3-backend--warstwy)
   - [Port (interfejs repozytorium)](#31-port--interfejs-repozytorium)
   - [Repozytorium SQL](#32-repozytorium-sql)
   - [Serwis — logika biznesowa](#33-serwis--logika-biznesowa)
   - [Handler HTTP](#34-handler-http)
4. [Frontend](#4-frontend)
   - [Model TypeScript](#41-model-typescript)
   - [MilestoneService](#42-milestoneservice)
   - [Komponenty](#43-komponenty)
   - [Routing](#44-routing)
5. [Endpointy API](#5-endpointy-api)
6. [Autentykacja i autoryzacja](#6-autentykacja-i-autoryzacja)
7. [Przepływy danych](#7-przepływy-danych)
8. [Walidacje i ograniczenia](#8-walidacje-i-ograniczenia)
9. [Mapa plików](#9-mapa-plików)

---

## 1. Model danych

### Backend — struct Go

**Plik:** `backend/internal/domain/models/milestone.go:9-19`

```go
type Milestone struct {
    ID          uuid.UUID  `db:"id" json:"id"`
    ProjectID   uuid.UUID  `db:"project_id" json:"project_id"`
    Name        string     `db:"name" json:"name"`
    Description string     `db:"description" json:"description"`
    Status      string     `db:"status" json:"status"`
    DueDate     *time.Time `db:"due_date" json:"due_date"`
    SortOrder   int        `db:"sort_order" json:"sort_order"`
    CreatedAt   time.Time  `db:"created_at" json:"created_at"`
    UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}
```

| Pole | Typ Go | Typ DB | Ograniczenia |
|------|--------|--------|--------------|
| `ID` | `uuid.UUID` | `UUID PRIMARY KEY` | auto `uuid_generate_v4()` |
| `ProjectID` | `uuid.UUID` | `UUID NOT NULL` | FK → `projects(id)` CASCADE |
| `Name` | `string` | `TEXT NOT NULL` | wymagany przy tworzeniu |
| `Description` | `string` | `TEXT NOT NULL DEFAULT ''` | domyślnie pusty |
| `Status` | `string` | `TEXT NOT NULL DEFAULT 'open'` | CHECK: `'open'` lub `'closed'` |
| `DueDate` | `*time.Time` | `DATE` | opcjonalny (nullable) |
| `SortOrder` | `int` | `INT NOT NULL DEFAULT 0` | do ręcznego porządkowania |
| `CreatedAt` | `time.Time` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | auto |
| `UpdatedAt` | `time.Time` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | auto |

### Schemat bazy danych

**Plik:** `backend/migrations/000001_initial_schema.up.sql:12-22`

```sql
CREATE TABLE milestones (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    project_id  UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    due_date    DATE,
    sort_order  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_milestones_project_id ON milestones(project_id);
```

### Frontend — interfejs TypeScript

**Plik:** `frontend/src/app/core/models/milestone.model.ts:1-11`

```typescript
export interface Milestone {
  id: string;
  project_id: string;
  name: string;
  description: string;
  status: string;           // 'open' | 'closed'
  due_date: string | null;  // ISO date string lub null
  sort_order: number;
  created_at: string;
  updated_at: string;
}
```

---

## 2. Relacje

```
┌─────────────────────────────────────────────────────────────┐
│                         RELACJE                             │
│                                                             │
│  projects ──────────────── milestones ──────────── tasks    │
│    1                           *               *       1    │
│                                                             │
│  FK: milestones.project_id → projects(id) CASCADE DELETE    │
│  FK: tasks.milestone_id → milestones(id) SET NULL DELETE    │
└─────────────────────────────────────────────────────────────┘
```

### Milestone → Project (Wiele-do-jednego)

- Każdy Milestone należy do dokładnie jednego Project
- `project_id` jest NOT NULL — Milestone bez projektu nie istnieje
- Usunięcie Project kasuje kaskadowo wszystkie jego Milestones
- Logika biznesowa: nie można modyfikować Milestone jeśli Project jest zarchiwizowany

### Milestone → Task (Jeden-do-wielu)

- Milestone może mieć wiele Tasks; Task ma co najwyżej jeden Milestone
- `tasks.milestone_id` jest nullable — Task może nie należeć do żadnego Milestone
- Usunięcie Milestone **nie** kasuje Tasks — ustawia `milestone_id = NULL` (SET NULL)
- Można filtrować Tasks po `milestone_id`
- Można przypisywać/zmieniać Milestone w widoku szczegółów Task

---

## 3. Backend — warstwy

### 3.1 Port — interfejs repozytorium

**Plik:** `backend/internal/domain/ports/milestone_repository.go:10-17`

```go
type MilestoneRepository interface {
    Create(ctx context.Context, m *models.Milestone) error
    ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Milestone, error)
    GetByID(ctx context.Context, id uuid.UUID) (*models.Milestone, error)
    Update(ctx context.Context, m *models.Milestone) error
    Delete(ctx context.Context, id uuid.UUID) error
}
```

Interfejs definiuje kontrakt — service wstrzykuje ten interfejs, nigdy konkretną implementację SQL.

### 3.2 Repozytorium SQL

**Plik:** `backend/internal/repository/milestone_repository.go`

Implementacja: struct `MilestoneRepo` wrappujący `*sqlx.DB`.

| Metoda | SQL | Zachowanie przy błędzie |
|--------|-----|------------------------|
| `Create` | `INSERT ... RETURNING *` | wrapper błędu z kontekstem |
| `ListByProject` | `SELECT * WHERE project_id=$1 ORDER BY sort_order, created_at` | pusty slice (nie błąd) jeśli brak wyników |
| `GetByID` | `SELECT * WHERE id=$1` | `sql.ErrNoRows` → `domain.ErrNotFound` |
| `Update` | `UPDATE ... WHERE id=$1` + sprawdzenie RowsAffected | 0 rows → `domain.ErrNotFound` |
| `Delete` | `DELETE WHERE id=$1` + sprawdzenie RowsAffected | 0 rows → `domain.ErrNotFound`; DB cascade ustawia `tasks.milestone_id=NULL` |

### 3.3 Serwis — logika biznesowa

**Plik:** `backend/internal/service/milestone_service.go`

**Interfejs serwisu** (linie 14-22):

```go
type MilestoneServicer interface {
    Create(ctx context.Context, projectID uuid.UUID, name, description string, dueDate *time.Time) (*models.Milestone, error)
    ListByProject(ctx context.Context, projectID uuid.UUID) ([]models.Milestone, error)
    GetByID(ctx context.Context, id uuid.UUID) (*models.Milestone, error)
    Update(ctx context.Context, id uuid.UUID, req UpdateMilestoneRequest) (*models.Milestone, error)
    Delete(ctx context.Context, id uuid.UUID) error
}
```

**Typ żądania update** (linie 24-33):

```go
type UpdateMilestoneRequest struct {
    Name        *string
    Description *string
    Status      *string
    DueDate     **time.Time  // podwójny pointer: odróżnia "brak pola" od "null"
    SortOrder   *int
}
```

**Zależności serwisu:**
- `MilestoneRepository` — persystencja
- `ProjectRepository` — walidacja "czy projekt jest zarchiwizowany"

**Metody i logika biznesowa:**

| Metoda | Logika |
|--------|--------|
| `checkProjectNotArchived` | Pobiera Project → zwraca `domain.ErrProjectArchived` jeśli `archived=true` |
| `Create` | Sprawdza archiwizację → generuje UUID → Status=`"open"`, SortOrder=`0` → repo.Create |
| `ListByProject` | Bezpośrednie przekazanie do repo |
| `GetByID` | Bezpośrednie przekazanie do repo |
| `Update` | Pobiera istniejący Milestone → sprawdza archiwizację → aplikuje opcjonalne pola → waliduje status → repo.Update |
| `Delete` | Pobiera Milestone → sprawdza archiwizację → repo.Delete |

**Walidacja statusu przy Update:**
```go
// tylko "open" lub "closed"
if *req.Status != "open" && *req.Status != "closed" {
    return nil, errors.New("status must be 'open' or 'closed'")
}
```

### 3.4 Handler HTTP

**Plik:** `backend/internal/handler/milestone_handler.go`

Struct `MilestoneHandler` wstrzykuje `service.MilestoneServicer`.

#### POST `/api/v1/projects/{id}/milestones` — Create

```
Body (JSON, max 1MB, unknown fields rejected):
{
  "name": "string"          // wymagany
  "description": "string"  // opcjonalny
  "due_date": "RFC3339"    // opcjonalny
}

Odpowiedzi:
201 Created → Milestone JSON
400 Bad Request → nieprawidłowe project UUID lub JSON
404 Not Found → projekt nie istnieje
422 Unprocessable Entity → brak name, projekt zarchiwizowany
500 Internal Server Error
```

#### GET `/api/v1/projects/{id}/milestones` — ListForProject

```
Odpowiedź 200 OK:
{
  "data": [ ...Milestone[] ],
  "pagination": { "total": N, "limit": 0, "offset": 0 }
}
```

#### GET `/api/v1/milestones/{id}` — GetByID

```
Odpowiedzi:
200 OK → Milestone JSON
400 → nieprawidłowe UUID
404 → Milestone nie istnieje
500
```

#### PATCH `/api/v1/milestones/{id}` — Update

```
Body (wszystkie pola opcjonalne, max 1MB):
{
  "name": "string",
  "description": "string",
  "status": "open" | "closed",
  "due_date": "RFC3339" | null,
  "sort_order": number
}

Odpowiedzi:
200 OK → zaktualizowany Milestone JSON
400 → nieprawidłowe UUID lub JSON
404 → Milestone lub projekt nie istnieje
422 → nieprawidłowy status, projekt zarchiwizowany
500
```

#### DELETE `/api/v1/milestones/{id}` — Delete

```
Odpowiedzi:
204 No Content → sukces (brak body)
400 → nieprawidłowe UUID
404 → Milestone lub projekt nie istnieje
422 → projekt zarchiwizowany
500
```

**Format błędu (wszystkie endpointy):**
```json
{
  "error": {
    "code": "ERROR_CODE_STRING",
    "message": "Czytelny opis błędu"
  }
}
```

---

## 4. Frontend

### 4.1 Model TypeScript

**Plik:** `frontend/src/app/core/models/milestone.model.ts`

Prosty interfejs — patrz sekcja 1.

### 4.2 MilestoneService

**Plik:** `frontend/src/app/core/services/milestone.service.ts`

```typescript
@Injectable({ providedIn: 'root' })
export class MilestoneService {
  private readonly http = inject(HttpClient);

  // GET /projects/{projectId}/milestones → Observable<Milestone[]>
  listForProject(projectId: string): Observable<Milestone[]>

  // POST /projects/{projectId}/milestones → Observable<Milestone>
  create(projectId: string, name: string, description?: string, dueDate?: string): Observable<Milestone>

  // PATCH /milestones/{id} → Observable<Milestone>
  update(id: string, data: Partial<Pick<Milestone, 'name'|'description'|'status'|'due_date'>>): Observable<Milestone>

  // DELETE /milestones/{id} → Observable<void>
  delete(id: string): Observable<void>

  // GET /milestones/{id} → Observable<Milestone>
  getById(id: string): Observable<Milestone>
}
```

Serwis odpakuje `ListResponse.data` na tablicę — komponenty dostają `Milestone[]` bezpośrednio.

### 4.3 Komponenty

#### ProjectDashboardComponent

**Plik:** `frontend/src/app/features/projects/project-dashboard/project-dashboard.component.ts`

Sygnały dotyczące Milestone:

```typescript
readonly milestones = signal<Milestone[]>([]);
readonly filterMilestoneId = signal<string | null>(null);
readonly manageMilestonesVisible = signal(false);
readonly newMilestoneName = signal('');
readonly editingMilestoneId = signal<string | null>(null);
readonly editingMilestoneName = signal('');
readonly milestoneOptions = computed(() => /* dropdown options */);
```

Metody:

| Metoda | Opis |
|--------|------|
| `openManageMilestones()` | Otwiera dialog zarządzania |
| `createMilestone()` | Tworzy nowy Milestone dla projektu |
| `startEditMilestone(m)` | Włącza tryb edycji inline |
| `saveEditMilestone()` | Persystuje edytowaną nazwę |
| `cancelEditMilestone()` | Anuluje edycję |
| `deleteMilestone(id)` | Usuwa Milestone |
| `reloadMilestones()` | Odświeża listę z backendu |
| `milestoneName(id)` | Lookup: id → nazwa (dla wyświetlania) |

Inicjalizacja: `ngOnInit` ładuje Milestones dla bieżącego projektu.

#### TaskDetailComponent

**Plik:** `frontend/src/app/features/projects/task-detail/task-detail.component.ts`

Sygnały:

```typescript
readonly milestones = signal<Milestone[]>([]);
readonly editingMilestone = signal(false);
```

Metody:

| Metoda | Opis |
|--------|------|
| `saveMilestone(milestoneId)` | Przypisuje/odpina Milestone do Task (PATCH task) |
| `getMilestoneName(id)` | Lookup: id → nazwa (dla wyświetlania) |

Funkcje szablonu:
- Wyświetlanie przypisanego Milestone w metadanych Task
- Klik do edycji: dropdown z opcją "None" + lista Milestones projektu
- Zapis przez `TaskService.update({ milestone_id })`, nie przez `MilestoneService`

### 4.4 Routing

**Plik:** `frontend/src/app/features/projects/projects.routes.ts`

Milestones **nie mają własnej trasy**. Są obsługiwane jako:
- Panel zarządzania (dialog) w widoku projektu (`:slug`)
- Metadane w widoku szczegółów Task (`:slug/tasks/:taskNumber`)

---

## 5. Endpointy API

Wszystkie endpointy wymagają autentykacji.

| Metoda | Ścieżka | Opis |
|--------|---------|------|
| `POST` | `/api/v1/projects/{id}/milestones` | Utwórz Milestone w projekcie |
| `GET` | `/api/v1/projects/{id}/milestones` | Lista Milestones projektu |
| `GET` | `/api/v1/milestones/{id}` | Pobierz jeden Milestone |
| `PATCH` | `/api/v1/milestones/{id}` | Zaktualizuj Milestone |
| `DELETE` | `/api/v1/milestones/{id}` | Usuń Milestone |

---

## 6. Autentykacja i autoryzacja

### Middleware

**Plik:** `backend/internal/middleware/auth.go`

Wszystkie milestone endpointy są chronione przez `AuthMiddleware(apiKey, jwtSecret)`.

Dwa tryby — sprawdzane kolejno:

| Tryb | Nagłówek | Wartość kontekstu `changed_by` | Błąd |
|------|----------|-------------------------------|------|
| API Key | `X-API-Key: {key}` | `"api"` | 401 jeśli klucz nieprawidłowy |
| JWT Bearer | `Authorization: Bearer {token}` | `"user"` | 401 jeśli token wygasł/nieprawidłowy |
| Brak | — | — | 401 "Authentication required" |

Wartość `changed_by` z kontekstu jest używana przez `TaskService` do logowania historii zmian Tasks (Milestone sam w sobie nie loguje historii).

### Autoryzacja na poziomie logiki

Brak RBAC — każdy uwierzytelniony użytkownik ma pełny dostęp. Jedyne ograniczenie:

- **Zarchiwizowany projekt** → 422 `PROJECT_ARCHIVED` przy tworzeniu, aktualizacji i usuwaniu Milestone

---

## 7. Przepływy danych

### Tworzenie Milestone

```
Frontend (ProjectDashboard)
  createMilestone()
  → MilestoneService.create(projectId, name)
  → POST /api/v1/projects/{projectId}/milestones

Backend
  MilestoneHandler.Create()
  → MilestoneService.Create()
    → checkProjectNotArchived(projectId)
    → Milestone{ID: uuid.New(), Status: "open", SortOrder: 0}
    → MilestoneRepo.Create()
      → INSERT INTO milestones ... RETURNING *

Odpowiedź: 201 + Milestone JSON

Frontend
  reloadMilestones() → signal update → UI
```

### Filtrowanie Tasks po Milestone

```
Frontend
  filterMilestoneId.set(milestoneId)
  → effect → loadTasks()
  → TaskService.list({ milestone_id: milestoneId })
  → GET /api/v1/tasks?milestone_id={id}

Backend
  TaskHandler.List()
  → TaskService.List(filter)
  → TaskRepo.List() WHERE milestone_id=$1

Odpowiedź: filtrowane Tasks
```

### Przypisanie Milestone do Task

```
Frontend (TaskDetail)
  saveMilestone(milestoneId)
  → TaskService.update(taskId, { milestone_id: milestoneId })
  → PATCH /api/v1/tasks/{taskId}

Backend
  TaskHandler.Update()
  → TaskService.Update(id, { MilestoneID: &uuid })
  → TaskRepo.Update() SET milestone_id=$1
  + historia zmian: task_history INSERT

Odpowiedź: 200 + zaktualizowany Task JSON
```

### Usunięcie Milestone

```
Frontend
  deleteMilestone(id)
  → MilestoneService.delete(id)
  → DELETE /api/v1/milestones/{id}

Backend
  MilestoneHandler.Delete()
  → MilestoneService.Delete()
    → checkProjectNotArchived(projectId)
    → MilestoneRepo.Delete()
      → DELETE FROM milestones WHERE id=$1
      DB automatycznie: UPDATE tasks SET milestone_id=NULL WHERE milestone_id=$1

Odpowiedź: 204 No Content

Frontend
  reloadMilestones()
```

---

## 8. Walidacje i ograniczenia

| Poziom | Reguła |
|--------|--------|
| **DB** | `status IN ('open', 'closed')` — CHECK constraint |
| **DB** | `project_id NOT NULL` — Milestone zawsze należy do projektu |
| **DB** | FK `project_id → projects(id) ON DELETE CASCADE` |
| **DB** | FK `tasks.milestone_id → milestones(id) ON DELETE SET NULL` |
| **Service** | Projekt nie może być zarchiwizowany (`ErrProjectArchived`) |
| **Service** | Status: tylko `"open"` lub `"closed"` |
| **Handler** | `name` wymagany przy Create (puste string → 422) |
| **Handler** | Body max 1 MB (`http.MaxBytesReader`) |
| **Handler** | Nieznane pola JSON odrzucane (`DisallowUnknownFields`) |
| **Handler** | UUID walidacja w path params |
| **Frontend** | Dropdown statusu z predefiniowanymi opcjami |
| **Frontend** | Milestone ładowane przy zmianie projektu |

---

## 9. Mapa plików

| Warstwa | Plik | Kluczowe linie |
|---------|------|----------------|
| **DB schema** | `backend/migrations/000001_initial_schema.up.sql` | 12-22 |
| **Domain model** | `backend/internal/domain/models/milestone.go` | 9-19 |
| **Domain errors** | `backend/internal/domain/errors.go` | 1-13 |
| **Port interface** | `backend/internal/domain/ports/milestone_repository.go` | 10-17 |
| **Repository** | `backend/internal/repository/milestone_repository.go` | 15-92 |
| **Service interface** | `backend/internal/service/milestone_service.go` | 14-22 |
| **Service impl** | `backend/internal/service/milestone_service.go` | 35-136 |
| **Handler** | `backend/internal/handler/milestone_handler.go` | 17-204 |
| **Auth middleware** | `backend/internal/middleware/auth.go` | 34-72 |
| **Router/wiring** | `backend/cmd/server/main.go` | 96-148 |
| **TS model** | `frontend/src/app/core/models/milestone.model.ts` | 1-11 |
| **TS service** | `frontend/src/app/core/services/milestone.service.ts` | 9-45 |
| **Dashboard** | `frontend/src/app/features/projects/project-dashboard/project-dashboard.component.ts` | 100-563 |
| **Task detail** | `frontend/src/app/features/projects/task-detail/task-detail.component.ts` | 562-999 |
| **Routes** | `frontend/src/app/features/projects/projects.routes.ts` | 1-26 |
