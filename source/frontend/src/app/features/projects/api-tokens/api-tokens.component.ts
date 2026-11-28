import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  inject,
  signal,
  computed,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { FormsModule, ReactiveFormsModule, FormBuilder, Validators } from '@angular/forms';
import { switchMap } from 'rxjs/operators';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { SelectModule } from 'primeng/select';
import { TagModule } from 'primeng/tag';
import { DialogModule } from 'primeng/dialog';
import { ConfirmDialogModule } from 'primeng/confirmdialog';
import { ToastModule } from 'primeng/toast';
import { DatePickerModule } from 'primeng/datepicker';
import { ApiTokenService } from '../../../core/services/api-token.service';
import { ProjectService } from '../../../core/services/project.service';
import { ApiToken, ApiTokenWithSecret, CreateApiTokenRequest, TokenScope } from '../../../core/models/api-token';
import { ProjectWithTaskCount } from '../../../core/models/project.model';

@Component({
  selector: 'app-api-tokens',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    ReactiveFormsModule,
    ButtonModule,
    InputTextModule,
    SelectModule,
    TagModule,
    DialogModule,
    ConfirmDialogModule,
    ToastModule,
    DatePickerModule,
  ],
  providers: [ConfirmationService, MessageService],
  template: `
    <p-toast />
    <p-confirmDialog />

    <div class="page-header">
      <h2>API Tokens</h2>
      <p-button label="New Token" icon="pi pi-plus" (onClick)="openCreateForm()" />
    </div>

    @if (loading()) {
      <p>Loading...</p>
    } @else {
      <table class="tokens-table">
        <thead>
          <tr>
            <th>Name</th>
            <th>Prefix</th>
            <th>Scope</th>
            @if (isGlobalView()) {
              <th>Project</th>
            }
            <th>Status</th>
            <th>Expires</th>
            <th>Last Used</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          @for (token of tokens(); track token.id) {
            <tr [class.inactive-row]="!token.is_active">
              <td>{{ token.name }}</td>
              <td><code class="token-prefix">{{ token.token_prefix }}••••••••</code></td>
              <td><p-tag [value]="token.scope" [severity]="token.scope === 'global' ? 'info' : 'secondary'" /></td>
              @if (isGlobalView()) {
                <td>{{ getProjectName(token.project_id) }}</td>
              }
              <td>
                @if (token.is_active) {
                  <p-tag value="active" severity="success" />
                } @else {
                  <p-tag value="inactive" severity="danger" />
                }
              </td>
              <td>
                @if (token.expires_at) {
                  @if (isExpired(token)) {
                    <p-tag [value]="formatDate(token.expires_at)" severity="danger" />
                  } @else {
                    {{ formatDate(token.expires_at) }}
                  }
                } @else {
                  <span class="muted">Never</span>
                }
              </td>
              <td>{{ token.last_used_at ? formatDate(token.last_used_at) : '—' }}</td>
              <td class="actions-cell">
                <p-button icon="pi pi-refresh" [text]="true" size="small" pTooltip="Regenerate" [disabled]="!token.is_active" (onClick)="confirmRegenerate(token)" />
                <p-button icon="pi pi-trash" [text]="true" size="small" severity="danger" pTooltip="Delete" (onClick)="confirmDelete(token)" />
              </td>
            </tr>
          } @empty {
            <tr>
              <td [attr.colspan]="isGlobalView() ? 8 : 7" class="empty-cell">No API tokens yet. Create one to get started.</td>
            </tr>
          }
        </tbody>
      </table>
    }

    <!-- Create form dialog -->
    <p-dialog
      header="Create API Token"
      [(visible)]="createDialogVisible"
      [modal]="true"
      [closable]="true"
      [dismissableMask]="false"
      [style]="{ width: '560px' }"
    >
      <form [formGroup]="createForm" (ngSubmit)="submitCreate()">
        <div class="form-group">
          <label>Name *</label>
          <input pInputText formControlName="name" style="width: 100%;" placeholder="e.g. CI Agent Token" />
        </div>
        <div class="form-group">
          <label>Scope</label>
          <p-select
            formControlName="scope"
            [options]="scopeOptions"
            optionLabel="label"
            optionValue="value"
            [disabled]="!isGlobalView()"
            style="width: 100%;"
          />
        </div>
        @if (createForm.controls.scope.value === 'project' && isGlobalView()) {
          <div class="form-group">
            <label>Project *</label>
            <p-select
              formControlName="project_id"
              [options]="projects()"
              optionLabel="name"
              optionValue="id"
              placeholder="Select a project"
              style="width: 100%;"
            />
          </div>
        }
        <div class="form-group">
          <label>Expiry (optional)</label>
          <p-datepicker
            formControlName="expires_at"
            [showTime]="false"
            dateFormat="yy-mm-dd"
            placeholder="No expiry"
            style="width: 100%;"
            [appendTo]="'body'"
          />
        </div>
        <div class="dialog-actions">
          <p-button label="Cancel" severity="secondary" (onClick)="closeCreateForm()" />
          <p-button label="Create" type="submit" [disabled]="isCreateDisabled()" />
        </div>
      </form>
    </p-dialog>

    <!-- One-time token modal -->
    <p-dialog
      [header]="newTokenDialogHeader()"
      [(visible)]="newTokenDialogVisible"
      [modal]="true"
      [closable]="true"
      [dismissableMask]="false"
      [closeOnEscape]="false"
      [style]="{ width: '560px' }"
    >
      <div class="token-reveal">
        <div class="token-warning">
          <i class="pi pi-exclamation-triangle"></i>
          <strong>Copy this token now.</strong> It will not be shown again.
        </div>
        <div class="token-value">
          <code>{{ newTokenPlaintext() }}</code>
          <p-button icon="pi pi-copy" [text]="true" size="small" (onClick)="copyToken()" pTooltip="Copy to clipboard" />
        </div>
        @if (setupCommand()) {
          <div class="setup-section">
            <div class="setup-header">
              <span class="setup-title">Quick Setup</span>
              <p-button icon="pi pi-copy" [text]="true" size="small" (onClick)="copySetupCommand()" pTooltip="Copy command" />
            </div>
            <pre class="setup-command"><code>{{ setupCommand() }}</code></pre>
          </div>
        }
      </div>
      <ng-template #footer>
        <p-button label="I've copied the token" (onClick)="closeNewTokenDialog()" />
      </ng-template>
    </p-dialog>
  `,
  styles: [`
    :host {
      display: block;
      padding: 1.5rem;
      max-width: 1100px;
    }

    .page-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin-bottom: 1.5rem;
    }

    .page-header h2 {
      margin: 0;
      font-size: 1.5rem;
      font-weight: 600;
    }

    .tokens-table {
      width: 100%;
      border-collapse: collapse;
      background: var(--p-surface-card);
      border-radius: 8px;
      overflow: hidden;
      border: 1px solid var(--p-surface-border);
    }

    .tokens-table th,
    .tokens-table td {
      padding: 0.75rem 1rem;
      text-align: left;
      border-bottom: 1px solid var(--p-surface-border);
    }

    .tokens-table th {
      font-size: 0.75rem;
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--p-text-muted-color);
      background: var(--p-surface-ground);
    }

    .tokens-table tbody tr:last-child td {
      border-bottom: none;
    }

    .tokens-table tbody tr:hover {
      background: var(--p-surface-hover);
    }

    .inactive-row {
      opacity: 0.5;
      text-decoration: line-through;
    }

    .token-prefix {
      font-family: monospace;
      background: var(--p-surface-ground);
      padding: 0.15rem 0.4rem;
      border-radius: 4px;
      font-size: 0.85rem;
    }

    .actions-cell {
      display: flex;
      gap: 0.25rem;
    }

    .empty-cell {
      text-align: center;
      color: var(--p-text-muted-color);
      padding: 2rem;
    }

    .muted {
      color: var(--p-text-muted-color);
    }

    .form-group {
      display: flex;
      flex-direction: column;
      gap: 0.4rem;
      margin-bottom: 1rem;
    }

    .dialog-actions {
      display: flex;
      justify-content: flex-end;
      gap: 0.5rem;
      margin-top: 1.5rem;
    }

    .token-reveal {
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }

    .token-warning {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      color: var(--p-orange-500);
      background: var(--p-orange-50);
      border: 1px solid var(--p-orange-200);
      border-radius: 6px;
      padding: 0.75rem 1rem;
    }

    .token-value {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      background: var(--p-surface-ground);
      border-radius: 6px;
      padding: 0.75rem 1rem;
      word-break: break-all;
    }

    .token-value code {
      flex: 1;
      font-family: monospace;
      font-size: 0.9rem;
    }

    .setup-section {
      display: flex;
      flex-direction: column;
      gap: 0.5rem;
      background: var(--p-surface-ground);
      border-radius: 8px;
      padding: 1rem;
    }

    .setup-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
    }

    .setup-title {
      font-weight: 600;
      font-size: 0.85rem;
    }

    .setup-command {
      margin: 0;
      white-space: pre-wrap;
      word-break: break-all;
      font-family: monospace;
      font-size: 0.8rem;
      line-height: 1.4;
    }
  `],
})
export class ApiTokensComponent implements OnInit {
  private readonly apiTokenService = inject(ApiTokenService);
  private readonly projectService = inject(ProjectService);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly confirmationService = inject(ConfirmationService);
  private readonly messageService = inject(MessageService);
  private readonly fb = inject(FormBuilder);

  readonly tokens = signal<ApiToken[]>([]);
  readonly loading = signal(false);
  readonly projectId = signal<string | null>(null);
  readonly projectSlug = signal<string | null>(null);

  /** True when we're on the global /settings/api-tokens route (no slug). */
  readonly isGlobalView = computed(() => this.projectId() === null);

  createDialogVisible = false;
  newTokenDialogVisible = false;
  readonly newTokenPlaintext = signal('');
  readonly newTokenDialogHeader = signal('New Token Created');
  readonly setupCommand = signal('');
  readonly projects = signal<ProjectWithTaskCount[]>([]);

  readonly scopeOptions = [
    { label: 'Global', value: 'global' as TokenScope },
    { label: 'Project', value: 'project' as TokenScope },
  ];

  readonly createForm = this.fb.nonNullable.group({
    name: ['', Validators.required],
    scope: ['global' as TokenScope],
    project_id: [null as string | null],
    expires_at: [null as Date | null],
  });

  ngOnInit(): void {
    const slug = this.route.snapshot.paramMap.get('slug');

    if (slug) {
      // Project-scoped route: resolve slug → projectId
      this.projectService
        .getById(slug)
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe(project => {
          this.projectId.set(project.id);
          this.projectSlug.set(project.slug);
          // Lock scope to project for project routes
          this.createForm.controls.scope.setValue('project');
          this.loadTokens();
        });
    } else {
      // Global route
      this.projectId.set(null);
      this.loadProjects();
      this.loadTokens();
    }
  }

  loadTokens(): void {
    this.loading.set(true);
    const pid = this.projectId();
    const obs = pid
      ? this.apiTokenService.listForProject(pid)
      : this.apiTokenService.list();

    obs.pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: tokens => {
        this.tokens.set(tokens);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  private loadProjects(): void {
    this.projectService
      .list()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(projects => this.projects.set(projects));
  }

  openCreateForm(): void {
    const pid = this.projectId();
    this.createForm.reset({
      name: '',
      scope: pid ? 'project' : 'global',
      project_id: null,
      expires_at: null,
    });
    this.createDialogVisible = true;
  }

  closeCreateForm(): void {
    this.createDialogVisible = false;
  }

  submitCreate(): void {
    if (this.createForm.invalid) return;
    const { name, scope, expires_at, project_id } = this.createForm.getRawValue();

    const req: CreateApiTokenRequest = {
      name,
      scope,
      project_id: scope === 'project' ? (this.projectId() ?? project_id ?? undefined) : null,
      expires_at: expires_at ? (expires_at as Date).toISOString() : null,
    };

    this.apiTokenService
      .create(req)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (result: ApiTokenWithSecret) => {
          this.closeCreateForm();
          this.newTokenPlaintext.set(result.token);
          this.setupCommand.set(this.buildSetupCommand(result.token, result.project_id));
          this.newTokenDialogHeader.set('Token Created — Copy Now');
          this.newTokenDialogVisible = true;
          this.loadTokens();
        },
        error: () => {
          this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to create token' });
        },
      });
  }

  confirmRegenerate(token: ApiToken): void {
    this.confirmationService.confirm({
      message: `Regenerate token "${token.name}"? The old token will stop working immediately.`,
      header: 'Regenerate Token',
      icon: 'pi pi-exclamation-triangle',
      accept: () => this.regenerate(token.id),
    });
  }

  regenerate(id: string): void {
    this.apiTokenService
      .regenerate(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (result: ApiTokenWithSecret) => {
          this.newTokenPlaintext.set(result.token);
          this.setupCommand.set(this.buildSetupCommand(result.token, result.project_id));
          this.newTokenDialogHeader.set('Token Regenerated — Copy Now');
          this.newTokenDialogVisible = true;
          this.loadTokens();
        },
        error: () => {
          this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to regenerate token' });
        },
      });
  }

  confirmDelete(token: ApiToken): void {
    this.confirmationService.confirm({
      message: `Delete token "${token.name}"? This cannot be undone.`,
      header: 'Delete Token',
      icon: 'pi pi-exclamation-triangle',
      accept: () => this.deleteToken(token.id),
    });
  }

  deleteToken(id: string): void {
    this.apiTokenService
      .delete(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => this.loadTokens(),
        error: () => {
          this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to delete token' });
        },
      });
  }

  closeNewTokenDialog(): void {
    this.newTokenDialogVisible = false;
    this.newTokenPlaintext.set('');
    this.setupCommand.set('');
  }

  async copyToken(): Promise<void> {
    const plaintext = this.newTokenPlaintext();
    if (!plaintext) return;
    try {
      await navigator.clipboard.writeText(plaintext);
      this.messageService.add({ severity: 'success', summary: 'Copied', detail: 'Token copied to clipboard' });
    } catch {
      this.messageService.add({ severity: 'warn', summary: 'Copy manually', detail: 'Auto-copy failed — please select and copy the token manually' });
    }
  }

  async copySetupCommand(): Promise<void> {
    const cmd = this.setupCommand();
    if (!cmd) return;
    try {
      await navigator.clipboard.writeText(cmd);
      this.messageService.add({ severity: 'success', summary: 'Copied', detail: 'Setup command copied to clipboard' });
    } catch {
      this.messageService.add({ severity: 'warn', summary: 'Copy manually', detail: 'Auto-copy failed — please select and copy the command manually' });
    }
  }

  private buildSetupCommand(token: string, projectId?: string | null): string {
    const baseUrl = `${window.location.origin}/api/v1`;
    // Per-key upsert helper: removes existing key line then appends new value — never overwrites the whole file
    // eslint-disable-next-line no-template-curly-in-string
    const upsertHelper = '_planko_set() { f="$1"; k="$2"; v="$3"; mkdir -p "$(dirname "$f")"; touch "$f"; t="$(mktemp)"; grep -v "^${k}=" "$f" 2>/dev/null > "$t"; printf \'%s=%s\\n\' "$k" "$v" >> "$t"; mv "$t" "$f"; }';
    if (token.startsWith('plk_p_')) {
      const fromList = projectId ? (this.projects().find(p => p.id === projectId)?.slug ?? null) : null;
      const slug = this.projectSlug() ?? fromList ?? this.route.snapshot.paramMap.get('slug') ?? '<project_slug>';
      return [
        upsertHelper,
        `_planko_set .planko PROJECT_SLUG ${slug}`,
        `_planko_set .planko PLANKO_API_KEY ${token}`,
        `grep -qxF '.planko' .gitignore 2>/dev/null || echo '.planko' >> .gitignore`,
        `echo "✓ Project token merged into .planko (other keys preserved)"`,
      ].join('\n');
    }
    // global token (plk_g_ and any other / default)
    return [
      upsertHelper,
      `_planko_set ~/.planko/config PLANKO_API_KEY ${token}`,
      `_planko_set ~/.planko/config PLANKO_BASE_URL ${baseUrl}`,
      `echo "✓ Global token merged into ~/.planko/config (other keys preserved)"`,
    ].join('\n');
  }

  isCreateDisabled(): boolean {
    if (this.createForm.invalid) return true;
    const { scope, project_id } = this.createForm.getRawValue();
    if (scope === 'project' && this.isGlobalView()) {
      return !project_id;
    }
    return false;
  }

  getProjectName(projectId: string | null): string {
    if (!projectId) return '—';
    const match = this.projects().find(p => p.id === projectId);
    return match ? match.name : projectId;
  }

  isExpired(token: ApiToken): boolean {
    if (!token.expires_at) return false;
    return new Date(token.expires_at) < new Date();
  }

  formatDate(dateStr: string): string {
    return new Date(dateStr).toLocaleDateString();
  }
}
