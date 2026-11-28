# Planko — Instrukcje dla Claude

Behavioral guidelines to reduce common LLM coding mistakes. Merge with project-specific instructions as needed.

**Tradeoff:** These guidelines bias toward caution over speed. For trivial tasks, use judgment.

## Commity — zakaz Co-Authored-By

**Nigdy nie dodawaj `Co-Authored-By` ani żadnej wzmianki o Claude/Anthropic w treści commitów.** Bez wyjątków.

## 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

## 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

## 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

## 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

Strong success criteria let you loop independently. Weak criteria ("make it work") require constant clarification.

---

**These guidelines are working if:** fewer unnecessary changes in diffs, fewer rewrites due to overcomplication, and clarifying questions come before implementation rather than after mistakes.

## Kontekst projektu

Minimalistyczny, self-hosted system zarządzania zadaniami projektowymi. Główny "klient" to agent AI, który przez REST API zarządza taskami na podstawie poleceń w języku naturalnym (często transkrypcji ze spotkań). Klient webowy jest drugorzędny — prosty podgląd listy z filtrowaniem.

**Brak systemu użytkowników** — jeden user, login/hasło w .env, API token w .env. Zero multi-tenancy.

### Kiedy zatrzymaj się i zapytaj (nie implementuj):
- Zmiana schematu bazy danych bez podanej migracji
- Dodawanie systemu użytkowników, ról lub multi-tenancy — to nie jest w scope
- Logika Markdown rendering po stronie backendu — backend przechowuje surowy MD, frontend renderuje
- Refaktoryzacja przekraczająca jeden plik gdy nie widzisz wszystkich zależności
- Dodawanie autentykacji OAuth, SSO lub innej poza JWT + API Key

### Kluczowe decyzje architektoniczne (nie zmieniaj bez pytania):
- **Dwie ścieżki auth równolegle:** JWT (frontend) + X-API-Key (agent AI)
- **Historia zmian:** każdy PATCH na tasku loguje diff do `task_history` z `changed_by` = 'user' lub 'api'
- **Zagnieżdżanie tasków:** dowolna głębokość przez `parent_id`, epic = task bez parenta (konwencja `[EPIC]` w tytule)
- **Markdown w opisach:** przechowywany jako surowy tekst, renderowany na froncie
- **Bulk operations:** agent AI może modyfikować wiele tasków jednym requestem

## Architektura projektu

```
planko/
├── frontend/          # Angular (standalone components, Angular Material)
├── backend/           # Go (chi router, sqlx, clean architecture)
├── docker-compose.yml
├── .env.example
└── README.md
```

Jeden backend, jeden frontend, jedna baza PostgreSQL. Brak mikroserwisów, brak message queue, brak cache layer — to mały projekt, trzymaj go małym.

---

## Frontend — Angular Best Practices (OBOWIĄZKOWE)

Każdy kod Angular pisany w tym projekcie MUSI przestrzegać poniższych zasad. Nie ma wyjątków.

### 1. Architektura komponentów

**Standalone components zawsze** — brak NgModules.

**Struktura katalogu:**
```
features/         # strony/widoki — smart components (mają logikę, wołają serwisy)
shared/components/ # dumb/presentational components (tylko @Input/@Output lub ControlValueAccessor)
core/services/    # serwisy singleton (providedIn: 'root')
core/models/      # interfejsy i typy
core/interceptors/ # HTTP interceptors (auth, error)
core/guards/      # route guards (functional CanActivateFn)
```

**Smart vs Dumb:**
- Smart component (feature): wstrzykuje serwisy, zarządza stanem, obsługuje side effects
- Dumb component (shared): przyjmuje dane przez `input()`, emituje zdarzenia przez `output()` — zero zależności od serwisów

### 2. Change Detection — OnPush wszędzie

```typescript
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  // ...
})
```

**Bez wyjątków.** Każdy nowy komponent musi mieć `OnPush`.

### 3. Signals zamiast RxJS w komponentach

Preferuj Angular Signals dla stanu UI komponentu:

```typescript
// DOBRZE
readonly loading = signal(false);
readonly items = signal<Task[]>([]);
readonly filteredItems = computed(() => this.items().filter(...));

// ZLE — nie używaj Subject/BehaviorSubject w komponentach
private loading$ = new BehaviorSubject(false);
```

RxJS jest OK w serwisach dla operacji async (HTTP, strumienie zdarzeń). W komponentach używaj `toSignal()` do konwersji:

```typescript
readonly data = toSignal(this.service.getData$(), { initialValue: [] });
```

**Reguły dot. signals:**
- `input()` zamiast `@Input()` — typowane, wsparcie dla required i transform
- `output()` zamiast `@Output()` — bez konieczności tworzenia EventEmitter
- `viewChild()` / `contentChild()` zamiast `@ViewChild` / `@ContentChild`
- `model()` dla two-way binding

```typescript
// DOBRZE
readonly taskId = input.required<string>();
readonly statusChange = output<TaskStatus>();

// ZLE
@Input() taskId!: string;
@Output() statusChange = new EventEmitter<TaskStatus>();
```

**Nigdy nie mutuj wartości w signal** — zawsze nowa referencja:
```typescript
items.update(arr => [...arr, newTask]);
```

### 4. inject() zamiast konstruktora

```typescript
// DOBRZE
export class TaskDetailComponent {
  private readonly taskService = inject(TaskService);
  private readonly route = inject(ActivatedRoute);
}

// ZLE
constructor(private taskService: TaskService) {}
```

### 5. Zarządzanie subskrypcjami — zapobieganie wyciekom pamięci

Zawsze używaj `takeUntilDestroyed()` dla subskrypcji w komponentach:

```typescript
export class MyComponent {
  private readonly destroyRef = inject(DestroyRef);

  ngOnInit(): void {
    this.service.data$.pipe(
      takeUntilDestroyed(this.destroyRef)
    ).subscribe(...);
  }
}
```

**Nigdy nie zostawiaj subskrypcji bez unsubscribe.**

### 6. Reactive Forms — typowane, nonNullable

```typescript
// DOBRZE — typowane, non-nullable
readonly form = inject(FormBuilder).nonNullable.group({
  title: ['', Validators.required],
  description: [''],
  status: ['todo' as TaskStatus],
  priority: ['medium' as TaskPriority],
});
```

### 7. Bezpieczeństwo — JWT i Markdown

- **JWT token**: przechowywać TYLKO przez `AuthService` — komponenty nigdy nie dotykają `localStorage` bezpośrednio
- **Markdown rendering**: sanityzuj HTML wyjście z `marked`/`ngx-markdown`. Opis taska to user input — potencjalny XSS
- **HTTP**: zawsze używaj `environment.apiUrl` — nigdy hardcoded URLs

### 8. Routing — lazy loading obowiązkowy

Każdy feature MUSI być lazy-loaded:

```typescript
// app.routes.ts
{
  path: 'projects',
  loadChildren: () => import('./features/projects/projects.routes').then(m => m.PROJECT_ROUTES)
}
```

**Functional guards**:
```typescript
export const authGuard: CanActivateFn = () => {
  const auth = inject(AuthService);
  const router = inject(Router);
  return auth.isLoggedIn() || router.createUrlTree(['/login']);
};
```

### 9. Serwisy HTTP — centralizacja

- Komponenty **nigdy** nie wołają `HttpClient` bezpośrednio
- Każda domena ma swój serwis: `ProjectService`, `TaskService`, `MilestoneService`
- Serwisy zwracają `Observable<T>`
- **Functional interceptors**:
  ```typescript
  export const authInterceptor: HttpInterceptorFn = (req, next) => {
    const token = inject(AuthService).getToken();
    if (!token) return next(req);
    return next(req.clone({ setHeaders: { Authorization: `Bearer ${token}` } }));
  };
  ```

### 10. Typowanie — strict TypeScript

- Brak `any` — zawsze konkretny typ lub `unknown` z type guard
- Brak `!` (non-null assertion) bez komentarza
- **Identyfikatory jako `string`** — UUID z API typujemy jako `string`
- Union types dla znanych wartości:
  ```typescript
  type TaskStatus = 'todo' | 'in_progress' | 'in_review' | 'done' | 'cancelled';
  type TaskPriority = 'urgent' | 'high' | 'medium' | 'low' | 'none';
  ```

### 11. Template — nowa składnia control flow

```html
<!-- DOBRZE -->
@if (task(); as t) {
  <h1>{{ t.title }}</h1>
} @else {
  <p>Ładowanie...</p>
}

@for (child of children(); track child.id) {
  <app-task-row [task]="child" />
} @empty {
  <p>Brak podzadań</p>
}

<!-- ZLE — stara składnia -->
<h1 *ngIf="task">{{ task.title }}</h1>
```

**`track` jest obowiązkowe w `@for`** — zawsze `track item.id`.

### 12. Markdown rendering

Opis tasków jest w Markdown. Reguły:
- Użyj `ngx-markdown` lub `marked` + `DomSanitizer`
- Renderuj MD → HTML tylko w trybie podglądu
- Edycja w prostym `<textarea>` — zero WYSIWYG
- Sanityzuj output — opis taska to user input (i agent input), potencjalny XSS

### 13. Wzorce do unikania

- `window.location.href = ...` — używaj `Router.navigate()`
- `setTimeout()` w logice biznesowej — przeprojektuj
- `@ViewChild` z `!` — używaj `viewChild()`
- `*ngIf` / `*ngFor` w nowym kodzie — używaj `@if` / `@for`
- `CommonModule` w imports standalone komponentu — importuj tylko konkretne pipes
- Podwójne źródło prawdy: signal **i** observable dla tego samego stanu
- **Nieużywane importy w `imports: []`** — każdy wpis w `imports: []` musi być używany w szablonie; Angular emituje NG8113 dla martwych importów. Usuń je zanim zgłosisz zmiany.
- **`?? []` na polach non-nullable** — nie używaj `t.field ?? []` gdy `field: T[]` jest już non-nullable w modelu; Angular emituje NG8102. Sprawdź typy w modelu przed dodaniem `??`.

---

## Backend Go — Best Practices (OBOWIĄZKOWE)

### 1. Clean Architecture — ścisłe respektowanie warstw

```
internal/
├── config/         # Wczytywanie .env
├── domain/
│   ├── models/     # Czyste structs: Project, Milestone, Task, TaskHistory
│   └── ports/      # Interfejsy: ProjectRepository, TaskRepository, etc.
├── handler/        # HTTP handlers — importuje service i domain, NIGDY repository
├── middleware/     # Auth (JWT + API Key), CORS, logging, recovery
├── repository/    # Implementacje SQL (sqlx) — implementuje interfejsy z ports/
├── service/       # Logika biznesowa — importuje tylko domain/
└── validator/     # Walidacja inputu
```

**Zasada krytyczna:** Handler NIGDY nie importuje repository bezpośrednio. Idzie przez service.

**Interfejsy repozytoriów** definiuj w `domain/ports/`:
```go
// domain/ports/task_repository.go
type TaskRepository interface {
    List(ctx context.Context, projectID uuid.UUID, filter TaskFilter) ([]models.Task, int, error)
    GetByID(ctx context.Context, id uuid.UUID) (*models.Task, error)
    Create(ctx context.Context, task *models.Task) error
    Update(ctx context.Context, task *models.Task) error
    Delete(ctx context.Context, id uuid.UUID) error
    GetChildren(ctx context.Context, parentID uuid.UUID) ([]models.Task, error)
    GetBreadcrumbs(ctx context.Context, taskID uuid.UUID) ([]models.BreadcrumbItem, error)
    BulkUpdate(ctx context.Context, tasks []models.TaskUpdate) error
    BulkCreate(ctx context.Context, tasks []models.Task) error
}
```

### 2. Historia zmian — krytyczna logika

**Każdy PATCH na tasku MUSI logować zmiany.** To jest w `TaskService`, nie w handlerze i nie w repozytorium.

Flow:
1. Handler dekoduje request, wyciąga `changed_by` z kontekstu (ustawiony przez AuthMiddleware)
2. Service pobiera stary task z repo
3. Service porównuje pole po polu stary vs nowy
4. Dla każdej zmiany: tworzy `TaskHistory{TaskID, FieldName, OldValue, NewValue, ChangedBy}`
5. Service wywołuje repo.Update + repo.CreateHistoryBatch w jednej transakcji

```go
// service/task_service.go
func (s *TaskService) UpdateTask(ctx context.Context, id uuid.UUID, req UpdateTaskRequest) (*models.Task, error) {
    oldTask, err := s.repo.GetByID(ctx, id)
    if err != nil { return nil, err }

    changes := diffTask(oldTask, req) // zwraca []TaskHistory
    if len(changes) == 0 { return oldTask, nil } // nic się nie zmieniło

    changedBy := middleware.GetChangedBy(ctx) // "user" lub "api"
    for i := range changes {
        changes[i].ChangedBy = changedBy
    }

    // Transakcja: update task + insert history
    updatedTask, err := s.repo.UpdateWithHistory(ctx, id, req, changes)
    return updatedTask, err
}
```

**Bulk operations:** ten sam mechanizm — dla każdego taska w batch diff + history.

### 3. Dual Auth Middleware

AuthMiddleware musi obsługiwać DWA tryby i ustawiać kontekst:

```go
func AuthMiddleware(apiKey, jwtSecret string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // Try API Key first
            if key := r.Header.Get("X-API-Key"); key != "" {
                if key == apiKey {
                    ctx := context.WithValue(r.Context(), changedByKey{}, "api")
                    next.ServeHTTP(w, r.WithContext(ctx))
                    return
                }
                // invalid key → 401
            }

            // Try JWT
            if token := extractBearerToken(r); token != "" {
                // validate JWT...
                ctx := context.WithValue(r.Context(), changedByKey{}, "user")
                next.ServeHTTP(w, r.WithContext(ctx))
                return
            }

            // No auth → 401
        })
    }
}
```

**Konwencja `changed_by`:**
- `"api"` = zmiana przez agenta AI (X-API-Key)
- `"user"` = zmiana przez człowieka (JWT z loginu)

### 4. Bezpieczeństwo HTTP

**Limit rozmiaru request body:**
```go
r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB
```

**Timeouty na serwerze HTTP:**
```go
srv := &http.Server{
    Addr:              ":8080",
    Handler:           router,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       15 * time.Second,
    WriteTimeout:      30 * time.Second,
    IdleTimeout:       60 * time.Second,
}
```

**JSON decoder strict mode:**
```go
dec := json.NewDecoder(r.Body)
dec.DisallowUnknownFields()
```

**Graceful shutdown** — obsłuż `SIGTERM` i wywołaj `srv.Shutdown(ctx)`.

### 5. Obsługa błędów i logowanie

**Zawsze loguj błędy 5xx** przez `slog` przed zwróceniem generic response:
```go
slog.ErrorContext(r.Context(), "failed to update task", "error", err, "task_id", taskID)
```

**Sentinel errors** definiuj w `domain/`:
```go
var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")
```

**Wrapping z kontekstem** — `%w` nie `%v`:
```go
return fmt.Errorf("update task %s: %w", taskID, err)
```

**Nie zwracaj surowych błędów do klienta.** Standardowy format:
```json
{ "error": { "code": "NOT_FOUND", "message": "Task not found" } }
```

### 6. Context i timeouty

- `ctx context.Context` jako pierwszy argument każdej funkcji I/O
- Nie twórz `context.Background()` w handlerach — używaj `r.Context()`
- `context.Value` tylko do request-scoped wartości (`changed_by`, `request_id`)

### 7. Identyfikatory — UUID

Wszystkie ID jako UUID (v4 lub v7). W Go: `github.com/google/uuid`. W bazie: kolumna `UUID PRIMARY KEY`. W API: serializuj jako string.

```go
type Task struct {
    ID          uuid.UUID  `db:"id" json:"id"`
    ProjectID   uuid.UUID  `db:"project_id" json:"project_id"`
    ParentID    *uuid.UUID `db:"parent_id" json:"parent_id"`
    MilestoneID *uuid.UUID `db:"milestone_id" json:"milestone_id"`
    Title       string     `db:"title" json:"title"`
    Description string     `db:"description" json:"description"`
    Status      string     `db:"status" json:"status"`
    Priority    string     `db:"priority" json:"priority"`
    SortOrder   int        `db:"sort_order" json:"sort_order"`
    CreatedAt   time.Time  `db:"created_at" json:"created_at"`
    UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}
```

### 8. SQL i baza danych

- **sqlx** z parametryzowanymi zapytaniami — nigdy `fmt.Sprintf` do budowania SQL
- **Transakcje** dla operacji wieloetapowych (update task + insert history)
- **N+1 queries** — sprawdzaj czy nie iterujesz po liście robiąc query w pętli. Używaj `WHERE id = ANY($1)` z preloadem
- **Recursive CTE** dla breadcrumbs — jedyne miejsce gdzie potrzebna rekurencja SQL
- **Migracje** przez `golang-migrate`, forward-only w produkcji
- **Connection pool** — konfiguruj `MaxOpenConns`, `MaxIdleConns`, `ConnMaxLifetime`

### 9. Konfiguracja

- Konfiguracja przez env vars — żaden secret w repo
- Walidacja konfiguracji przy starcie — fail fast jeśli brakuje `DB_HOST`, `API_KEY`, `JWT_SECRET`
- Stała struktura `Config` z metodą `Load()` — nie `os.Getenv` w runtime

### 10. Testy

- Testy integracyjne po każdej zmianie: `go test ./...`
- **Tabelka testów** (`tests := []struct{...}{...}`) zamiast wielu `TestX_caseY`
- **Testuj historię zmian** — po PATCH sprawdź czy `task_history` ma prawidłowe wpisy z prawidłowym `changed_by`
- **Testuj bulk operations** — sprawdź czy każdy task w batch ma swoją historię
- **Testuj oba tryby auth** — request z API Key vs request z JWT → różny `changed_by`

### 11. Wzorce do unikania

- `pool *sql.DB` przekazywany do handlerów — handler nie powinien znać DB, tylko service
- `fmt.Sprintf` do budowania SQL
- `panic`/`log.Fatal` poza `main.go`
- Globalne stany (`var db *sql.DB` na poziomie pakietu) — zawsze przez DI
- Ignorowanie zwracanych błędów (`_ = something()`) bez komentarza dlaczego
- Historia zmian w handlerze zamiast w service — logika diffowania należy do service layer

---

## Workflow przy zmianach

1. **Przed zmianą**: przeczytaj odpowiednie pliki w warstwie której dotykasz + jej zależności
2. **Frontend**: po zmianie — `ng build` i `ng test` jeśli dotyczyło logiki
3. **Backend**: po zmianie — `go build ./...`, `go test ./...`, `go vet ./...`
4. **Migracje DB**: każda zmiana schematu = migracja w `migrations/`, nigdy ręczne `ALTER TABLE`
5. **Przy nowym endpoincie**: dopisz minimum 1 test happy path + 1 unauthorized
6. **Przy zmianie logiki task update**: sprawdź czy historia zmian nadal działa poprawnie

---

<!-- rtk-instructions v2 -->
# RTK (Rust Token Killer) - Token-Optimized Commands

## Golden Rule

**Always prefix commands with `rtk`**. If RTK has a dedicated filter, it uses it. If not, it passes through unchanged. This means RTK is always safe to use.

**Important**: Even in command chains with `&&`, use `rtk`:
```bash
# ❌ Wrong
git add . && git commit -m "msg" && git push

# ✅ Correct
rtk git add . && rtk git commit -m "msg" && rtk git push
```

## RTK Commands by Workflow

### Build & Compile (80-90% savings)
```bash
rtk cargo build         # Cargo build output
rtk cargo check         # Cargo check output
rtk cargo clippy        # Clippy warnings grouped by file (80%)
rtk tsc                 # TypeScript errors grouped by file/code (83%)
rtk lint                # ESLint/Biome violations grouped (84%)
rtk prettier --check    # Files needing format only (70%)
rtk next build          # Next.js build with route metrics (87%)
```

### Test (60-99% savings)
```bash
rtk cargo test          # Cargo test failures only (90%)
rtk go test             # Go test failures only (90%)
rtk jest                # Jest failures only (99.5%)
rtk vitest              # Vitest failures only (99.5%)
rtk playwright test     # Playwright failures only (94%)
rtk pytest              # Python test failures only (90%)
rtk rake test           # Ruby test failures only (90%)
rtk rspec               # RSpec test failures only (60%)
rtk test <cmd>          # Generic test wrapper - failures only
```

### Git (59-80% savings)
```bash
rtk git status          # Compact status
rtk git log             # Compact log (works with all git flags)
rtk git diff            # Compact diff (80%)
rtk git show            # Compact show (80%)
rtk git add             # Ultra-compact confirmations (59%)
rtk git commit          # Ultra-compact confirmations (59%)
rtk git push            # Ultra-compact confirmations
rtk git pull            # Ultra-compact confirmations
rtk git branch          # Compact branch list
rtk git fetch           # Compact fetch
rtk git stash           # Compact stash
rtk git worktree        # Compact worktree
```

Note: Git passthrough works for ALL subcommands, even those not explicitly listed.

### GitHub (26-87% savings)
```bash
rtk gh pr view <num>    # Compact PR view (87%)
rtk gh pr checks        # Compact PR checks (79%)
rtk gh run list         # Compact workflow runs (82%)
rtk gh issue list       # Compact issue list (80%)
rtk gh api              # Compact API responses (26%)
```

### JavaScript/TypeScript Tooling (70-90% savings)
```bash
rtk pnpm list           # Compact dependency tree (70%)
rtk pnpm outdated       # Compact outdated packages (80%)
rtk pnpm install        # Compact install output (90%)
rtk npm run <script>    # Compact npm script output
rtk npx <cmd>           # Compact npx command output
```

### Files & Search (60-75% savings)
```bash
rtk ls <path>           # Tree format, compact (65%)
rtk read <file>         # Code reading with filtering (60%)
rtk grep <pattern>      # Search grouped by file (75%)
rtk find <pattern>      # Find grouped by directory (70%)
```

### Analysis & Debug (70-90% savings)
```bash
rtk err <cmd>           # Filter errors only from any command
rtk log <file>          # Deduplicated logs with counts
rtk json <file>         # JSON structure without values
rtk deps                # Dependency overview
rtk env                 # Environment variables compact
rtk summary <cmd>       # Smart summary of command output
rtk diff                # Ultra-compact diffs
```

### Infrastructure (85% savings)
```bash
rtk docker ps           # Compact container list
rtk docker images       # Compact image list
rtk docker logs <c>     # Deduplicated logs
rtk kubectl get         # Compact resource list
rtk kubectl logs        # Deduplicated pod logs
```

### Network (65-70% savings)
```bash
rtk curl <url>          # Compact HTTP responses (70%)
rtk wget <url>          # Compact download output (65%)
```

### Meta Commands
```bash
rtk gain                # View token savings statistics
rtk gain --history      # View command history with savings
rtk discover            # Analyze Claude Code sessions for missed RTK usage
rtk proxy <cmd>         # Run command without filtering (for debugging)
rtk init                # Add RTK instructions to CLAUDE.md
rtk init --global       # Add RTK to ~/.claude/CLAUDE.md
```

## Token Savings Overview

| Category | Commands | Typical Savings |
|----------|----------|-----------------|
| Tests | vitest, playwright, cargo test | 90-99% |
| Build | next, tsc, lint, prettier | 70-87% |
| Git | status, log, diff, add, commit | 59-80% |
| GitHub | gh pr, gh run, gh issue | 26-87% |
| Package Managers | pnpm, npm, npx | 70-90% |
| Files | ls, read, grep, find | 60-75% |
| Infrastructure | docker, kubectl | 85% |
| Network | curl, wget | 65-70% |

Overall average: **60-90% token reduction** on common development operations.
<!-- /rtk-instructions -->

<!-- GSD:project-start source:PROJECT.md -->
## Project

**Planko**

A minimalist, self-hosted project task management system designed as an AI-first platform. The primary client is an AI agent that manages tasks via REST API based on natural language commands (often meeting transcriptions). A secondary web client provides a clean, professional UI for humans to view, filter, and edit tasks.

**Core Value:** The AI agent can reliably create, update, and bulk-modify tasks through the REST API, and a human can instantly see what changed through a polished web interface.

### Constraints

- **Tech stack**: Go (chi, sqlx, slog, golang-migrate) + Angular (standalone, PrimeNG) + PostgreSQL — locked in
- **Auth**: Static credentials in .env only — no user registration, no OAuth
- **Deployment**: Docker Compose (Postgres + backend + frontend) — no k8s, no cloud services
- **Data model**: Schema as specified in prompt — 4 tables (projects, milestones, tasks, task_history)
- **API**: REST under /api/v1/, JSON responses, standard error format
<!-- GSD:project-end -->

<!-- GSD:stack-start source:research/STACK.md -->
## Technology Stack

## Recommended Stack
### Core Technologies
| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| Go | 1.25.x (latest: 1.25.4) | Backend runtime | Current stable series (1.24 is previous LTS); slog is stdlib, no extra deps |
| Angular | 20.x | Frontend SPA | Signals + Zoneless reached stable in v20; standalone components first-class |
| PostgreSQL | 17.x (17.10) | Primary database | Stable, well-supported; 18.x just released — avoid for first build |
| chi | v5.2.5 | HTTP router | Lightweight, idiomatic, stdlib-compatible; minimum Go 1.22 enforced |
| pgx/v5 | v5.9.2 | PostgreSQL driver | lib/pq is in maintenance mode; pgx is the 2025 community standard |
| sqlx | v1.4.0 | SQL extensions | Struct scanning, named queries on top of database/sql; used via pgx stdlib |
| golang-migrate | v4.19.1 | DB migrations | Forward-only, CLI + library, native PostgreSQL support |
| PrimeNG | 20.x (20.x, match Angular) | UI component library | Richer than Angular Material for task UIs; tree, table, timeline built-in |
### Supporting Libraries
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| golang-jwt/jwt | v5.3.0 | JWT issuing and validation | Dual-auth middleware: JWT path for frontend login |
| google/uuid | v1.6.0+ | UUID generation | All entity IDs; use `uuid.New()` (v4) or `uuid.NewV7()` (time-ordered) |
| @primeuix/themes | matches PrimeNG 20 | PrimeNG theming preset | Import Aura preset + override design tokens via `definePreset` |
| ngx-markdown | 20.x | Markdown rendering | Task descriptions stored as raw MD; render on frontend with DomSanitizer |
| nginx (Alpine) | 1.27-alpine | Angular static file server | Minimal runtime container; SPA routing via `try_files $uri /index.html` |
### Development Tools
| Tool | Purpose | Notes |
|------|---------|-------|
| Docker + Docker Compose | Container orchestration | Multi-stage builds: Go scratch/alpine final; Angular node-alpine → nginx-alpine |
| golang-migrate CLI | Run migrations manually | `migrate -path ./migrations -database $DSN up` |
| `go vet` + `slog` | Static analysis + structured logging | Part of Go toolchain; no extra dep needed for slog (stdlib since Go 1.21) |
| Angular CLI | Project scaffolding, build, test | `ng build --configuration production` for Docker stage |
## Installation
# Go backend — add to go.mod via:
# golang-migrate CLI (with postgres tag)
# Angular frontend
## Alternatives Considered
| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| pgx/v5 + pgx/stdlib | lib/pq | Never for new projects — lib/pq is maintenance-mode only |
| sqlx | Pure pgx (no sqlx) | If you drop database/sql entirely and use pgxpool directly; simpler but loses struct scanning |
| sqlx | GORM | Never here — GORM hides SQL, makes recursive CTEs and history logging harder to reason about |
| golang-migrate | Atlas / goose | Atlas adds schema diffing (overkill); goose is fine but golang-migrate has better CLI ergonomics |
| PrimeNG | Angular Material | Material is fine for simple CRUD; PrimeNG wins for tree tables, timelines, filterable data tables |
| ngx-markdown | marked + DomSanitizer manually | ngx-markdown wraps marked and provides Angular pipe/directive — less boilerplate |
| nginx-alpine | node:alpine to serve Angular | Never serve Angular with Node in production — nginx is the correct static server |
| chi | gorilla/mux | gorilla/mux archived; chi is the maintained alternative with middleware ecosystem |
| chi | stdlib net/http (Go 1.22+) | Acceptable for trivial APIs; chi adds middleware stacking, route groups, and subrouters |
## What NOT to Use
| Avoid | Why | Use Instead |
|-------|-----|-------------|
| lib/pq | Maintenance mode since ~2021; no active development; missing pgx binary protocol gains | pgx/v5 |
| GORM | ORM hides SQL — recursive CTEs (breadcrumbs) and diff-based history logging require raw SQL anyway | sqlx + hand-written SQL |
| BehaviorSubject / Subject in components | CLAUDE.md explicitly prohibits; Angular 20 signals are stable and the correct primitive | `signal()`, `computed()`, `toSignal()` |
| NgModules | CLAUDE.md explicitly prohibits; standalone components are the Angular 20 default | Standalone components + `providers: []` |
| `*ngIf` / `*ngFor` directives | Deprecated syntax in Angular 17+; CLAUDE.md explicitly prohibits | `@if` / `@for` control flow blocks |
| gorilla/mux | Archived — no bug fixes or security patches | chi v5 |
| JWT in localStorage (direct) | Security risk; CLAUDE.md: components never touch localStorage directly | `AuthService.getToken()` only |
| Angular Universal (SSR) | Not needed — no SEO requirement for a self-hosted single-user tool | Client-side rendering only |
## Stack Patterns by Variant
- Use `pgx/v5/stdlib` to get a `*sql.DB` from pgxpool, then wrap with sqlx:
- This preserves sqlx struct scanning while getting pgx connection pooling.
- Single `AuthMiddleware` checks `X-API-Key` header first, falls back to `Authorization: Bearer`
- Sets `changed_by` = `"api"` or `"user"` in context — consumed by TaskService for history logging
- No library needed for API key check — plain string comparison
- Import `Aura` preset from `@primeuix/themes/aura`
- Extend with `definePreset(Aura, { ... })` for brand colors
- Configure in `app.config.ts` via `providePrimeNG({ theme: { preset: customPreset } })`
- No global CSS import needed — PrimeNG 19+ is CSS-variable-based, fully customizable via design tokens
## Version Compatibility
| Package | Compatible With | Notes |
|---------|-----------------|-------|
| PrimeNG 20.x | Angular 20.x | PrimeNG major version matches Angular major version — this is the official policy |
| ngx-markdown 20.x | Angular 20.x | Same major-version alignment policy as PrimeNG |
| chi v5.2.5 | Go 1.22+ (enforced) | Minimum Go bumped in v5.2.5; use Go 1.25 |
| pgx v5.9.2 | Go 1.21+ | stdlib wrapper is `pgx/v5/stdlib`; use with sqlx v1.4.0 |
| golang-migrate v4.19.1 | pgx v5 | Use `database/postgres` tag, not `pgx` tag, when using sqlx+pgx/stdlib |
| golang-jwt v5.3.0 | Go 1.21+ | Minimum Go requirement set explicitly in v5.3.0 |
## Sources
- [Go Release History](https://go.dev/doc/devel/release) — Go 1.25 confirmed stable (Aug 2025)
- [Angular Versioning and Releases](https://angular.dev/reference/releases) — Angular 20 released May 28, 2025; Signals + Zoneless stable in v20
- [PrimeNG npm](https://www.npmjs.com/package/primeng) — v21.1.7 is latest; v20.x matches Angular 20
- [PrimeNG Theming v20](https://v20.primeng.org/theming) — Aura preset, definePreset pattern, design tokens
- [ngx-markdown npm](https://www.npmjs.com/package/ngx-markdown) — v20.x for Angular 20 (major version alignment)
- [chi releases](https://github.com/go-chi/chi/releases) — v5.2.5 (Feb 2025), requires Go 1.22+
- [pgx v5 pkg.go.dev](https://pkg.go.dev/github.com/jackc/pgx/v5) — v5.9.2 (Apr 2026), MIT license
- [sqlx releases](https://github.com/jmoiron/sqlx/releases) — v1.4.0 latest
- [golang-jwt/jwt](https://pkg.go.dev/github.com/golang-jwt/jwt/v5) — v5.3.0 (Jul 2025)
- [google/uuid](https://pkg.go.dev/github.com/google/uuid) — v1.6.0, supports UUID v7
- [golang-migrate releases](https://github.com/golang-migrate/migrate/releases) — v4.19.1 (Nov 2025)
- [PostgreSQL Release Notes](https://www.postgresql.org/docs/release/) — 17.10 current minor; 18.x just released
- [pgx vs lib/pq comparison](https://preslav.me/2022/05/13/pq-or-pgx-choosing-the-right-postgresql-golang-driver/) — pgx recommended for all new Go projects
- [Docker multi-stage builds](https://docs.docker.com/build/building/multi-stage/) — Official Docker docs
<!-- GSD:stack-end -->

<!-- GSD:conventions-start source:CONVENTIONS.md -->
## Conventions

Conventions not yet established. Will populate as patterns emerge during development.
<!-- GSD:conventions-end -->

<!-- GSD:architecture-start source:ARCHITECTURE.md -->
## Architecture

Architecture not yet mapped. Follow existing patterns found in the codebase.
<!-- GSD:architecture-end -->

<!-- GSD:workflow-start source:GSD defaults -->
## GSD Workflow Enforcement

Before using Edit, Write, or other file-changing tools, start work through a GSD command so planning artifacts and execution context stay in sync.

Use these entry points:
- `/gsd:quick` for small fixes, doc updates, and ad-hoc tasks
- `/gsd:debug` for investigation and bug fixing
- `/gsd:execute-phase` for planned phase work

Do not make direct repo edits outside a GSD workflow unless the user explicitly asks to bypass it.
<!-- GSD:workflow-end -->

<!-- GSD:profile-start -->
## Developer Profile

> Profile not yet configured. Run `/gsd:profile-user` to generate your developer profile.
> This section is managed by `generate-claude-profile` -- do not edit manually.
<!-- GSD:profile-end -->
