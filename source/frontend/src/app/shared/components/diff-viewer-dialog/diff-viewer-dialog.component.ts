import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  HostListener,
  inject,
  input,
  OnInit,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ButtonModule } from 'primeng/button';
import { SelectModule } from 'primeng/select';
import { SelectButtonModule } from 'primeng/selectbutton';
import { PanelModule } from 'primeng/panel';
import { TooltipModule } from 'primeng/tooltip';
import { MessageService } from 'primeng/api';
import { Diff2HtmlUI } from 'diff2html/lib/ui/js/diff2html-ui-slim.js';
import { CustomFieldService } from '../../../core/services/custom-field.service';
import { PanelService } from '../../../core/services/panel.service';
import { DiffMeta, DiffVersionMeta, DiffVersion } from '../../../core/models/custom-field.model';
import { HttpErrorResponse } from '@angular/common/http';

@Component({
  selector: 'app-diff-viewer-dialog',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    FormsModule,
    ButtonModule,
    SelectModule,
    SelectButtonModule,
    PanelModule,
    TooltipModule,
  ],
  template: `
    <!-- Backdrop -->
    <div class="dvd-backdrop" (click)="onClose()"></div>

    <!-- Dialog -->
    <div class="dvd-dialog">
      <!-- Header -->
      <div class="dvd-header">
        <h3>{{ fieldName() }}</h3>
        <p-button icon="pi pi-times" [text]="true" size="small" (onClick)="onClose()" />
      </div>

      <!-- Toolbar -->
      <div class="dvd-toolbar">
        <!-- Format toggle -->
        <p-selectButton
          [options]="formatOptions"
          [ngModel]="outputFormat()"
          (ngModelChange)="outputFormat.set($event)"
          optionLabel="label"
          optionValue="value"
          [allowEmpty]="false"
          size="small"
        />

        <!-- Version selector -->
        @if (versions().length > 0) {
          <p-select
            [options]="versionOptions()"
            [ngModel]="currentVersionId()"
            (ngModelChange)="onVersionChange($event)"
            optionLabel="label"
            optionValue="value"
            placeholder="Select version..."
            [style]="{ 'min-width': '160px' }"
          />
        }

        <!-- Stats bar -->
        @if (stats(); as s) {
          <div class="dvd-stats">
            <span>{{ s.filesChanged }} file(s)</span>
            <span class="ins">+{{ s.additions }}</span>
            <span class="del">-{{ s.deletions }}</span>
          </div>
        }

        <!-- Action buttons -->
        <div class="dvd-actions">
          <p-button
            [icon]="copied() ? 'pi pi-check' : 'pi pi-copy'"
            [severity]="copied() ? 'success' : 'secondary'"
            [text]="true"
            size="small"
            pTooltip="Copy diff"
            (onClick)="copyDiff()"
          />
          <p-button
            [icon]="editMode() ? 'pi pi-times' : 'pi pi-pencil'"
            [text]="true"
            size="small"
            [pTooltip]="editMode() ? 'Cancel edit' : 'Edit diff'"
            (onClick)="editMode.set(!editMode())"
          />
        </div>
      </div>

      <!-- Body -->
      <div class="dvd-body">
        @if (loading()) {
          <div class="dvd-empty">
            Loading...
          </div>
        } @else if (editMode()) {
          <!-- Edit mode -->
          <div class="dvd-edit">
            @if (validationError()) {
              <div class="dvd-edit-error">{{ validationError() }}</div>
            }
            <textarea
              class="dvd-edit-textarea"
              [ngModel]="editValue()"
              (ngModelChange)="editValue.set($event)"
              placeholder="Paste unified diff here..."
            ></textarea>
            <div class="dvd-edit-actions">
              <p-button label="Cancel" severity="secondary" size="small" (onClick)="editMode.set(false)" />
              <p-button label="Validate & Save" size="small" [disabled]="!editValue()" (onClick)="saveDiff()" />
            </div>
          </div>
        } @else if (currentContent()) {
          <!-- Diff view rendered by Diff2HtmlUI into the real DOM element -->
          <div #diffContainer class="diff-container"></div>
        } @else {
          <div class="dvd-empty">
            No diff content available.
          </div>
        }
      </div>

      <!-- Version History collapsible footer -->
      @if (versions().length > 0) {
        <div class="dvd-footer">
          <p-panel header="Version History" [toggleable]="true" [collapsed]="true" styleClass="diff-history-panel">
            <div class="dvd-history-list">
              @for (v of versions(); track v.id) {
                <div class="dvd-history-row">
                  <span class="dvd-history-version">v{{ v.version_number }}</span>
                  <span class="dvd-history-meta">
                    {{ v.created_by }} · {{ v.created_at | date:'dd.MM.yyyy HH:mm' }}
                  </span>
                  <p-button label="View" size="small" [text]="true" (onClick)="viewVersion(v)" />
                  <p-button label="Restore" size="small" [text]="true" severity="secondary" (onClick)="restoreVersion(v)" />
                </div>
              }
            </div>
          </p-panel>
        </div>
      }
    </div>
  `,
  styles: [`
    :host {
      display: contents;
    }

    .dvd-backdrop {
      position: fixed;
      inset: 0;
      background: rgba(0, 0, 0, 0.6);
      z-index: 1000;
      backdrop-filter: blur(2px);
    }

    .dvd-dialog {
      position: fixed;
      inset: 5% 5%;
      background: var(--p-surface-card);
      border-radius: 8px;
      z-index: 1001;
      display: flex;
      flex-direction: column;
      box-shadow: 0 20px 60px rgba(0, 0, 0, 0.3);
      overflow: hidden;
    }

    .dvd-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 1rem 1.25rem;
      border-bottom: 1px solid var(--p-surface-border);
      flex-shrink: 0;

      h3 {
        margin: 0;
        font-size: 1rem;
        font-weight: 600;
      }
    }

    .dvd-toolbar {
      display: flex;
      align-items: center;
      gap: 0.75rem;
      padding: 0.75rem 1.25rem;
      border-bottom: 1px solid var(--p-surface-border);
      flex-shrink: 0;
      flex-wrap: wrap;
    }

    .dvd-stats {
      display: flex;
      gap: 0.75rem;
      font-size: 0.8rem;
      color: var(--p-text-muted-color);
      margin-left: auto;

      .ins { color: #22c55e; }
      .del { color: #ef4444; }
    }

    .dvd-actions {
      display: flex;
      gap: 0.5rem;
      margin-left: auto;
    }

    .dvd-body {
      flex: 1;
      overflow: auto;
      background: var(--p-surface-ground);
      padding: 0;
    }

    .dvd-empty {
      display: flex;
      align-items: center;
      justify-content: center;
      height: 100%;
      color: var(--p-text-muted-color);
    }

    .dvd-edit {
      display: flex;
      flex-direction: column;
      height: 100%;
      padding: 1rem;
    }

    .dvd-edit-error {
      background: var(--p-red-100);
      border: 1px solid var(--p-red-300);
      border-radius: 4px;
      padding: 0.5rem 0.75rem;
      margin-bottom: 0.75rem;
      color: var(--p-red-700);
      font-size: 0.85rem;
    }

    .dvd-edit-textarea {
      flex: 1;
      font-family: monospace;
      font-size: 0.85rem;
      padding: 0.75rem;
      border: 1px solid var(--p-surface-300);
      border-radius: 4px;
      resize: none;
      background: var(--p-surface-ground);
      color: var(--p-text-color);
    }

    .dvd-edit-actions {
      display: flex;
      gap: 0.5rem;
      margin-top: 0.75rem;
      justify-content: flex-end;
    }

    .dvd-footer {
      flex-shrink: 0;
      border-top: 1px solid var(--p-surface-border);
    }

    .dvd-history-list {
      max-height: 200px;
      overflow-y: auto;
    }

    .dvd-history-row {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      padding: 0.35rem 0;
      border-bottom: 1px solid var(--p-surface-200);
      font-size: 0.85rem;
    }

    .dvd-history-version {
      color: var(--p-text-muted-color);
      min-width: 30px;
    }

    .dvd-history-meta {
      flex: 1;
      color: var(--p-text-muted-color);
    }

    .diff-container {
      font-size: 0.8rem;
      padding: 1rem;
    }

    ::ng-deep .diff-history-panel .p-panel-content {
      padding: 0.5rem 1rem;
    }
  `],
})
export class DiffViewerDialogComponent implements OnInit {
  private readonly customFieldService = inject(CustomFieldService);
  private readonly panelService = inject(PanelService);
  private readonly messageService = inject(MessageService);
  private readonly destroyRef = inject(DestroyRef);

  readonly taskId = input.required<string>();
  readonly fieldId = input.required<string>();
  readonly fieldName = input.required<string>();
  readonly startInEditMode = input<boolean>(false);
  readonly diffMeta = input<DiffMeta | undefined>(undefined);

  readonly closed = output<void>();
  readonly saved = output<void>();

  readonly versions = signal<DiffVersionMeta[]>([]);
  readonly currentVersionId = signal<string | null>(null);
  readonly currentContent = signal<string>('');
  readonly outputFormat = signal<'line-by-line' | 'side-by-side'>('line-by-line');
  readonly editMode = signal(false);
  readonly editValue = signal('');
  readonly validationError = signal<string | null>(null);
  readonly copied = signal(false);
  readonly loading = signal(false);

  private readonly diffContainer = viewChild<ElementRef<HTMLDivElement>>('diffContainer');

  readonly formatOptions = [
    { label: 'Inline', value: 'line-by-line' },
    { label: 'Side-by-side', value: 'side-by-side' },
  ];

  readonly versionOptions = computed(() =>
    this.versions().map(v => ({
      label: `v${v.version_number} (${v.created_by})`,
      value: v.id,
    }))
  );

  readonly stats = computed(() => {
    const meta = this.diffMeta();
    const versions = this.versions();
    const currentId = this.currentVersionId();
    const isLatest = versions.length > 0 && versions[versions.length - 1]?.id === currentId;
    if (meta && isLatest) {
      return {
        filesChanged: meta.files_changed,
        additions: meta.additions,
        deletions: meta.deletions,
      };
    }
    // Fallback: local regex parse when viewing older version or no meta
    const content = this.currentContent();
    if (!content) return null;
    let additions = 0;
    let deletions = 0;
    const lines = content.split('\n');
    for (const line of lines) {
      if (line.startsWith('--- ') || line.startsWith('+++ ')) continue;
      if (line.startsWith('+')) additions++;
      else if (line.startsWith('-')) deletions++;
    }
    const filesChanged = (content.match(/^--- /gm) ?? []).length;
    return { filesChanged, additions, deletions };
  });

  constructor() {
    effect(() => {
      if (this.startInEditMode()) {
        this.editMode.set(true);
      }
    });

    effect(() => {
      const content = this.currentContent();
      const format = this.outputFormat();
      const editing = this.editMode();
      const isLoading = this.loading();
      const container = this.diffContainer()?.nativeElement;

      // Only render when the diff view is actually visible
      if (!container || editing || isLoading || !content) return;

      try {
        const ui = new Diff2HtmlUI(container, content, {
          drawFileList: true,
          matching: 'lines',
          diffStyle: 'word',
          outputFormat: format,
          highlight: false,
          synchronisedScroll: true,
          fileListToggle: false,
          fileListStartVisible: true,
          fileContentToggle: false,
        });
        ui.draw();
      } catch {
        container.innerHTML = '<p style="padding: 1rem;">Failed to render diff.</p>';
      }
    });
  }

  ngOnInit(): void {
    this.loadVersions();
  }

  private loadVersions(): void {
    this.loading.set(true);
    this.customFieldService
      .listDiffVersions(this.taskId(), this.fieldId())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: versions => {
          this.versions.set(versions);
          this.loading.set(false);
          if (versions.length > 0) {
            const latest = versions[versions.length - 1];
            this.currentVersionId.set(latest.id);
            this.loadVersionContent(latest.id);
          }
        },
        error: () => {
          this.loading.set(false);
        },
      });
  }

  private loadVersionContent(versionId: string): void {
    this.customFieldService
      .getDiffVersion(this.taskId(), this.fieldId(), versionId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: v => {
          this.currentContent.set(v.content);
          this.editValue.set(v.content);
        },
        error: () => {},
      });
  }

  onVersionChange(versionId: string): void {
    this.currentVersionId.set(versionId);
    this.loadVersionContent(versionId);
  }

  viewVersion(v: DiffVersionMeta): void {
    this.onVersionChange(v.id);
  }

  restoreVersion(v: DiffVersionMeta): void {
    this.customFieldService
      .restoreDiffVersion(this.taskId(), this.fieldId(), v.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: newVersion => {
          this.messageService.add({ severity: 'success', summary: 'Restored', detail: `Created v${newVersion.version_number}` });
          this.loadVersions();
          this.saved.emit();
        },
        error: () => {
          this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to restore version' });
        },
      });
  }

  saveDiff(): void {
    const value = this.editValue();
    if (!value) return;
    this.validationError.set(null);
    this.customFieldService
      .setValues(this.taskId(), [{ field_id: this.fieldId(), value }])
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.editMode.set(false);
          this.loadVersions();
          this.saved.emit();
        },
        error: (err: HttpErrorResponse) => {
          if (err.status === 422 && err.error?.error?.details) {
            const details = err.error.error.details as Array<{ message: string }>;
            this.validationError.set(details[0]?.message ?? 'Invalid diff');
          } else {
            this.validationError.set('Failed to save diff. Please check the content.');
          }
        },
      });
  }

  copyDiff(): void {
    const content = this.currentContent();
    if (!content) return;
    // Using setTimeout for UI feedback is intentional — not business logic (CLAUDE.md §4 exception)
    navigator.clipboard.writeText(content).then(() => {
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    });
  }

  @HostListener('document:keydown.escape')
  onEscape(): void {
    if (this.editMode()) {
      this.editMode.set(false);
      return;
    }
    this.onClose();
  }

  onClose(): void {
    this.panelService.close('center');
    this.closed.emit();
  }
}
