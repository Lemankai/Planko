import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  HostListener,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { ButtonModule } from 'primeng/button';
import { SelectModule } from 'primeng/select';
import { SelectButtonModule } from 'primeng/selectbutton';
import { TooltipModule } from 'primeng/tooltip';
import { MessageService } from 'primeng/api';
import { Diff2HtmlUI } from 'diff2html/lib/ui/js/diff2html-ui-slim.js';
import { parse as diff2htmlParse } from 'diff2html/lib-esm/diff2html.js';
import { getHtmlId } from 'diff2html/lib-esm/render-utils.js';
import { CustomFieldService } from '../../../core/services/custom-field.service';
import { TaskService } from '../../../core/services/task.service';
import { ProjectService } from '../../../core/services/project.service';
import { LayoutService } from '../../../core/services/layout.service';
import { DiffVersionMeta, DiffVersion } from '../../../core/models/custom-field.model';
import { TaskDetail } from '../../../core/models/task.model';
import { Project } from '../../../core/models/project.model';
import { HttpErrorResponse } from '@angular/common/http';

@Component({
  selector: 'app-diff-viewer-page',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DatePipe, FormsModule, RouterLink, ButtonModule, SelectModule, SelectButtonModule, TooltipModule],
  template: `
    @if (notFound()) {
      <div class="dvp-notfound">
        Task or field not found.
        <a [routerLink]="['/projects']">Back to projects</a>
      </div>
    } @else {
      <div class="dvp-header">
        <a class="dvp-back" (click)="goBack()">
          <i class="pi pi-arrow-left"></i> Back to task
        </a>
        <h2>{{ fieldName() }}</h2>
        <div class="dvp-controls">
          <p-selectButton
            [options]="formatOptions"
            [ngModel]="outputFormat()"
            (ngModelChange)="outputFormat.set($event)"
            optionLabel="label"
            optionValue="value"
            [allowEmpty]="false"
            size="small"
          />
          @if (versions().length > 0) {
            <p-select
              [options]="versionOptions()"
              [ngModel]="currentVersionId()"
              (ngModelChange)="onVersionChange($event)"
              optionLabel="label"
              optionValue="value"
              [style]="{ 'min-width': '160px' }"
            />
          }
          @if (stats(); as s) {
            <div class="dvp-stats">
              <span>{{ s.filesChanged }} file(s)</span>
              <span class="ins">+{{ s.additions }}</span>
              <span class="del">-{{ s.deletions }}</span>
            </div>
          }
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
            (onClick)="editMode() ? cancelEdit() : enterEditMode()"
          />
        </div>
      </div>

      <div class="dvp-layout">
        @if (!loading() && !editMode() && parsedFiles().length > 0) {
          <aside class="dvp-file-list">
            @for (file of parsedFiles(); track file.anchor) {
              <button
                type="button"
                class="dvp-file-item"
                [class.active]="activeFile() === file.anchor"
                [title]="file.name"
                (click)="scrollToFile(file.anchor)"
              >
                <span class="file-name">{{ file.shortName }}</span>
                <span class="file-stats">
                  <span class="ins">+{{ file.addedLines }}</span>
                  <span class="del">-{{ file.deletedLines }}</span>
                </span>
              </button>
            }
          </aside>
        }
        <div class="dvp-body">
          @if (loading()) {
            <div class="dvp-empty">Loading...</div>
          } @else if (editMode()) {
            <div class="dvp-edit">
              @if (validationError()) {
                <div class="dvp-edit-error">{{ validationError() }}</div>
              }
              <textarea
                class="dvp-edit-textarea"
                [ngModel]="editValue()"
                (ngModelChange)="editValue.set($event)"
                placeholder="Paste unified diff here..."
              ></textarea>
              <div class="dvp-edit-actions">
                <p-button label="Cancel" severity="secondary" size="small" (onClick)="cancelEdit()" />
                <p-button label="Validate & Save" size="small" [disabled]="!editValue()" (onClick)="saveDiff()" />
              </div>
            </div>
          } @else if (currentContent()) {
            <div #diffContainer class="diff-container"></div>
          } @else {
            <div class="dvp-empty">
              No diff content yet. Click <i class="pi pi-pencil"></i> to add one.
            </div>
          }
        </div>
      </div>

      @if (versions().length > 0) {
        <div class="dvp-history">
          <h3>Version History</h3>
          <div class="dvp-history-list">
            @for (v of versions(); track v.id) {
              <div class="dvp-history-row">
                <span class="dvp-history-version">v{{ v.version_number }}</span>
                <span class="dvp-history-meta">{{ v.created_by }} · {{ v.created_at | date:'dd.MM.yyyy HH:mm' }}</span>
                <p-button label="View" size="small" [text]="true" (onClick)="viewVersion(v)" />
                <p-button label="Restore" size="small" [text]="true" severity="secondary" (onClick)="restoreVersion(v)" />
              </div>
            }
          </div>
        </div>
      }
    }
  `,
  styles: [`
    :host { display: block; }

    .dvp-header {
      position: sticky;
      top: 0;
      z-index: 10;
      background: var(--p-surface-card);
      border-bottom: 1px solid var(--p-surface-border);
      padding: 0.75rem 1.25rem;
      display: grid;
      grid-template-columns: auto 1fr auto;
      align-items: center;
      gap: 1rem;

      h2 { margin: 0; font-size: 1rem; font-weight: 600; }

      @media (max-width: 768px) {
        grid-template-columns: 1fr;
        .dvp-controls { grid-column: 1; flex-wrap: wrap; }
      }
    }

    .dvp-back {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      color: var(--p-text-color);
      cursor: pointer;
      text-decoration: none;
      &:hover { color: var(--p-primary-color); }
    }

    .dvp-controls {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      flex-wrap: wrap;
    }

    .dvp-stats {
      display: flex;
      gap: 0.75rem;
      font-size: 0.8rem;
      color: var(--p-text-muted-color);
      .ins { color: #22c55e; }
      .del { color: #ef4444; }
    }

    .dvp-layout {
      display: flex;
      height: calc(100vh - 56px);
      overflow: hidden;
    }

    .dvp-file-list {
      width: 280px;
      min-width: 280px;
      border-right: 1px solid var(--p-surface-border);
      background: var(--p-surface-card);
      overflow-y: auto;
      padding: 0.5rem 0;
    }

    .dvp-file-item {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.5rem;
      width: 100%;
      padding: 0.5rem 1rem;
      background: none;
      border: none;
      border-left: 3px solid transparent;
      cursor: pointer;
      font-size: 0.8rem;
      color: var(--p-text-color);
      text-align: left;
      transition: background 0.15s;
      &:hover { background: var(--p-surface-hover); }
      &.active {
        background: var(--p-surface-100);
        border-left-color: var(--p-primary-color);
      }
      .file-name {
        flex: 1;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .file-stats { display: flex; gap: 0.4rem; font-variant-numeric: tabular-nums; }
      .ins { color: #22c55e; }
      .del { color: #ef4444; }
    }

    .dvp-body {
      flex: 1;
      overflow: auto;
      min-width: 0;
    }

    .dvp-empty {
      padding: 3rem 1.5rem;
      text-align: center;
      color: var(--p-text-muted-color);
    }

    .diff-container {
      padding: 1rem 1.25rem;
      font-size: 0.8rem;
    }

    .dvp-edit {
      padding: 1rem 1.25rem;
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
      min-height: 60vh;
    }

    .dvp-edit-textarea {
      width: 100%;
      flex: 1;
      min-height: 50vh;
      font-family: monospace;
      font-size: 0.85rem;
      padding: 0.75rem;
      border: 1px solid var(--p-surface-300);
      border-radius: 4px;
      background: var(--p-surface-ground);
      color: var(--p-text-color);
      resize: vertical;
    }

    .dvp-edit-error {
      background: var(--p-red-100);
      border: 1px solid var(--p-red-300);
      border-radius: 4px;
      padding: 0.5rem 0.75rem;
      color: var(--p-red-700);
      font-size: 0.85rem;
    }

    .dvp-edit-actions {
      display: flex;
      gap: 0.5rem;
      justify-content: flex-end;
    }

    .dvp-history {
      padding: 1rem 1.25rem;
      border-top: 1px solid var(--p-surface-border);
      h3 { font-size: 0.9rem; margin: 0 0 0.5rem; color: var(--p-text-muted-color); }
    }

    .dvp-history-row {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      padding: 0.35rem 0;
      border-bottom: 1px solid var(--p-surface-200);
      font-size: 0.85rem;
      .dvp-history-version { color: var(--p-text-muted-color); min-width: 30px; }
      .dvp-history-meta { flex: 1; color: var(--p-text-muted-color); }
    }

    .dvp-notfound {
      padding: 3rem 1.5rem;
      text-align: center;
    }

    @media (max-width: 768px) {
      .dvp-layout { flex-direction: column; height: auto; }
      .dvp-file-list { width: 100%; min-width: 0; max-height: 200px; border-right: 0; border-bottom: 1px solid var(--p-surface-border); }
    }
  `],
})
export class DiffViewerPageComponent {
  private readonly customFieldService = inject(CustomFieldService);
  private readonly taskService = inject(TaskService);
  private readonly projectService = inject(ProjectService);
  private readonly messageService = inject(MessageService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly layoutService = inject(LayoutService);

  // Route state
  private slug = '';
  private taskNumber = 0;
  private fieldId_ = '';

  readonly task = signal<TaskDetail | null>(null);
  readonly project = signal<Project | null>(null);
  readonly versions = signal<DiffVersionMeta[]>([]);
  readonly currentVersionId = signal<string | null>(null);
  readonly currentContent = signal<string>('');
  readonly outputFormat = signal<'line-by-line' | 'side-by-side'>('line-by-line');
  readonly editMode = signal(false);
  readonly editValue = signal('');
  readonly validationError = signal<string | null>(null);
  readonly copied = signal(false);
  readonly loading = signal(false);
  readonly notFound = signal(false);
  readonly activeFile = signal<string | null>(null);

  private readonly diffContainerRef = viewChild<ElementRef<HTMLDivElement>>('diffContainer');

  private fileObserver?: IntersectionObserver;

  readonly formatOptions = [
    { label: 'Inline', value: 'line-by-line' },
    { label: 'Side-by-side', value: 'side-by-side' },
  ];

  readonly fieldName = computed(() => {
    const t = this.task();
    if (!t) return '';
    const val = t.custom_fields?.find(v => v.field_id === this.fieldId_);
    return val?.field_name ?? '';
  });

  readonly versionOptions = computed(() =>
    this.versions().map(v => ({
      label: `v${v.version_number} (${v.created_by})`,
      value: v.id,
    }))
  );

  readonly stats = computed(() => {
    const t = this.task();
    const versions = this.versions();
    const currentId = this.currentVersionId();
    const isLatest = versions.length > 0 && versions[versions.length - 1]?.id === currentId;

    if (isLatest && t) {
      const val = t.custom_fields?.find(v => v.field_id === this.fieldId_);
      const meta = val?.diff_meta;
      if (meta) {
        return {
          filesChanged: meta.files_changed,
          additions: meta.additions,
          deletions: meta.deletions,
        };
      }
    }

    // Fallback: local regex parse for older versions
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

  readonly parsedFiles = computed(() => {
    const content = this.currentContent();
    if (!content) return [];
    try {
      const files = diff2htmlParse(content);
      return files.map(f => ({
        name: f.newName || f.oldName,
        shortName: this.shortenPath(f.newName || f.oldName),
        addedLines: f.addedLines,
        deletedLines: f.deletedLines,
        anchor: getHtmlId({ oldName: f.oldName, newName: f.newName }),
      }));
    } catch {
      return [];
    }
  });

  constructor() {
    // Hide app sidebar on mount, restore on destroy
    this.layoutService.setSidebarVisible(false);
    this.destroyRef.onDestroy(() => this.layoutService.setSidebarVisible(true));
    this.destroyRef.onDestroy(() => this.fileObserver?.disconnect());

    // Diff rendering effect
    effect(() => {
      const content = this.currentContent();
      const format = this.outputFormat();
      const editing = this.editMode();
      const isLoading = this.loading();
      const container = this.diffContainerRef()?.nativeElement;

      if (!container || editing || isLoading || !content) return;

      try {
        const ui = new Diff2HtmlUI(container, content, {
          drawFileList: false,
          matching: 'lines',
          diffStyle: 'word',
          outputFormat: format,
          highlight: false,
          synchronisedScroll: true,
          fileContentToggle: false,
        });
        ui.draw();
        this.patchFileListLinks();
        this.observeActiveFile();
      } catch {
        if (container) {
          container.innerHTML = '<p style="padding: 1rem;">Failed to render diff.</p>';
        }
      }
    });

    // Route params subscription
    this.route.paramMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(params => {
        this.slug = params.get('slug') ?? '';
        const rawTaskNumber = params.get('taskNumber') ?? '0';
        // Accept both "PO-2" and bare "2"
        this.taskNumber = parseInt(
          rawTaskNumber.includes('-') ? rawTaskNumber.split('-').pop() ?? '0' : rawTaskNumber,
          10
        );
        this.fieldId_ = params.get('fieldId') ?? '';

        this.notFound.set(false);
        this.task.set(null);
        this.versions.set([]);
        this.currentContent.set('');
        this.currentVersionId.set(null);
        this.editMode.set(false);

        this.loadTask();
      });

    // Query params for edit mode
    this.route.queryParamMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(queryParams => {
        if (queryParams.get('edit') === 'true') {
          // Will be applied once content loads in loadTask → loadVersions → ngAfterVersionsLoad
          this._pendingEditMode = true;
        }
      });
  }

  private _pendingEditMode = false;

  private shortenPath(path: string): string {
    if (!path) return '';
    const parts = path.split('/');
    return parts.length <= 2 ? path : `…/${parts.slice(-2).join('/')}`;
  }

  scrollToFile(anchor: string): void {
    const container = this.diffContainerRef()?.nativeElement;
    const el = container?.querySelector(`[id="${anchor}"]`);
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    this.activeFile.set(anchor);
  }

  private patchFileListLinks(): void {
    const container = this.diffContainerRef()?.nativeElement;
    if (!container) return;
    const links = container.querySelectorAll<HTMLAnchorElement>('a[href^="#d2h-"]');
    links.forEach(link => {
      link.addEventListener('click', (e: Event) => {
        e.preventDefault();
        const targetId = link.getAttribute('href')?.substring(1);
        if (targetId) {
          const target = container.querySelector(`[id="${targetId}"]`);
          target?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        }
      });
    });
  }

  private observeActiveFile(): void {
    const container = this.diffContainerRef()?.nativeElement;
    if (!container) return;
    this.fileObserver?.disconnect();
    this.fileObserver = new IntersectionObserver(
      entries => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            const id = (entry.target as HTMLElement).id;
            if (id) this.activeFile.set(id);
          }
        }
      },
      { root: container, rootMargin: '0px 0px -70% 0px', threshold: 0 }
    );
    container.querySelectorAll('.d2h-file-wrapper[id], .d2h-file-header[id]').forEach(el => {
      this.fileObserver!.observe(el);
    });
  }

  private loadTask(): void {
    this.loading.set(true);
    this.taskService
      .getByProjectAndNumber(this.slug, this.taskNumber)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: task => {
          this.task.set(task);
          this.loading.set(false);

          // Load project for back-navigation prefix
          this.projectService
            .getById(this.slug)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe(project => this.project.set(project));

          this.loadVersions();
        },
        error: () => {
          this.loading.set(false);
          this.notFound.set(true);
        },
      });
  }

  private loadVersions(): void {
    const task = this.task();
    if (!task) return;
    this.customFieldService
      .listDiffVersions(task.id, this.fieldId_)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: versions => {
          this.versions.set(versions);
          if (versions.length > 0) {
            const latest = versions[versions.length - 1];
            this.currentVersionId.set(latest.id);
            this.loadVersionContent(latest.id);
          } else if (this._pendingEditMode) {
            this._pendingEditMode = false;
            this.editMode.set(true);
          }
        },
        error: () => {},
      });
  }

  private loadVersionContent(versionId: string): void {
    const task = this.task();
    if (!task) return;
    this.customFieldService
      .getDiffVersion(task.id, this.fieldId_, versionId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (v: DiffVersion) => {
          this.currentContent.set(v.content);
          this.editValue.set(v.content);
          if (this._pendingEditMode) {
            this._pendingEditMode = false;
            this.editMode.set(true);
          }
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
    const task = this.task();
    if (!task) return;
    this.customFieldService
      .restoreDiffVersion(task.id, this.fieldId_, v.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: newVersion => {
          this.messageService.add({
            severity: 'success',
            summary: 'Restored',
            detail: `Created v${newVersion.version_number}`,
          });
          this.loadVersions();
        },
        error: () => {
          this.messageService.add({
            severity: 'error',
            summary: 'Error',
            detail: 'Failed to restore version',
          });
        },
      });
  }

  saveDiff(): void {
    const task = this.task();
    if (!task) return;
    const value = this.editValue();
    if (!value) return;
    this.validationError.set(null);
    this.customFieldService
      .setValues(task.id, [{ field_id: this.fieldId_, value }])
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.editMode.set(false);
          this.loadVersions();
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

  enterEditMode(): void {
    this.editMode.set(true);
  }

  cancelEdit(): void {
    this.editMode.set(false);
    this.validationError.set(null);
  }

  goBack(): void {
    const prefix = this.project()?.prefix ?? '';
    const taskNum = this.task()?.task_number ?? this.taskNumber;
    this.router.navigate(['/projects', this.slug, 'tasks', `${prefix}-${taskNum}`]);
  }

  @HostListener('document:keydown.escape')
  onEscape(): void {
    if (this.editMode()) {
      this.cancelEdit();
      return;
    }
    this.goBack();
  }
}
