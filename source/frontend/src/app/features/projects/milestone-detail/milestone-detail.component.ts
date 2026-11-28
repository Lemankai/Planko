import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { TextareaModule } from 'primeng/textarea';
import { SelectModule } from 'primeng/select';
import { TagModule } from 'primeng/tag';
import { ProgressBarModule } from 'primeng/progressbar';
import { CheckboxModule } from 'primeng/checkbox';
import { DatePickerModule } from 'primeng/datepicker';
import { InputNumberModule } from 'primeng/inputnumber';
import { MultiSelectModule } from 'primeng/multiselect';
import { TooltipModule } from 'primeng/tooltip';
import { MarkdownModule } from 'ngx-markdown';
import { MilestoneService, MilestoneUpdatePayload } from '../../../core/services/milestone.service';
import { CustomFieldService } from '../../../core/services/custom-field.service';
import { TaskService } from '../../../core/services/task.service';
import {
  MilestoneDetail,
  MilestoneStatus,
  CriterionItem,
} from '../../../core/models/milestone.model';
import { CustomFieldDefinition } from '../../../core/models/custom-field.model';
import { Task } from '../../../core/models/task.model';

type Severity = 'info' | 'success' | 'warn' | 'secondary' | 'danger' | 'contrast';

@Component({
  selector: 'app-milestone-detail',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    ButtonModule, InputTextModule, TextareaModule, SelectModule, TagModule,
    ProgressBarModule, CheckboxModule, DatePickerModule, InputNumberModule,
    MultiSelectModule, TooltipModule, MarkdownModule,
  ],
  template: `
    <!-- ── Header: Name ── -->
    <div class="ms-header">
      @if (editingName()) {
        <div class="ms-name-edit">
          <input pInputText
            [ngModel]="nameDraft()"
            (ngModelChange)="nameDraft.set($event)"
            (keydown.enter)="saveName()"
            (keydown.escape)="editingName.set(false)"
            style="flex:1; font-size:1rem;" />
          <p-button icon="pi pi-check" [text]="true" size="small" (onClick)="saveName()" />
          <p-button icon="pi pi-times" [text]="true" size="small" (onClick)="editingName.set(false)" />
        </div>
      } @else {
        <div class="ms-name-row" (click)="startEditName()" pTooltip="Click to edit name" tooltipPosition="top">
          <h2 class="ms-name">{{ detail()?.name }}</h2>
          <i class="pi pi-pencil ms-name-edit-hint"></i>
        </div>
      }
    </div>

    <!-- ── Meta bar: Status + Due Date ── -->
    <div class="ms-meta-bar">
      <div class="ms-meta-item">
        <i class="pi pi-flag ms-meta-icon"></i>
        <p-select
          [options]="statusOptions"
          [ngModel]="detail()?.status ?? 'planning'"
          (ngModelChange)="saveStatus($event)"
          optionLabel="label"
          optionValue="value"
          [style]="{minWidth:'110px'}" />
      </div>

      <div class="ms-meta-sep"></div>

      <div class="ms-meta-item">
        <i class="pi pi-calendar ms-meta-icon"></i>
        <p-datepicker
          [ngModel]="dueDateDraft()"
          (ngModelChange)="onDueDateChange($event)"
          [showButtonBar]="true"
          dateFormat="dd.mm.yy"
          placeholder="No due date"
          [style]="{width:'auto'}" />
      </div>
    </div>

    <!-- ── Progress ── -->
    <div class="ms-progress-block">
      <div class="ms-progress-header">
        <span class="md-label" style="margin-bottom:0;">Progress</span>
        <span class="ms-progress-pct">{{ progressPercent() }}%</span>
      </div>
      <p-progressbar [value]="progressPercent()" [showValue]="false" [style]="{height:'6px'}" />
      <div class="ms-progress-sub">
        {{ detail()?.completed_task_count }}/{{ detail()?.task_count }} tasks complete
      </div>
    </div>

    <!-- ── Description ── -->
    <section class="md-section">
      <div class="ms-section-header">
        <span class="md-label">Description</span>
        @if (!editingDescription()) {
          <p-button icon="pi pi-pencil" [text]="true" size="small" (onClick)="startEditDescription()" />
        }
      </div>
      @if (editingDescription()) {
        <textarea pTextarea
          [ngModel]="descriptionDraft()"
          (ngModelChange)="descriptionDraft.set($event)"
          rows="5"
          style="width:100%;"></textarea>
        <div class="ms-edit-actions">
          <p-button label="Cancel" severity="secondary" [text]="true" (onClick)="editingDescription.set(false)" />
          <p-button label="Save" (onClick)="saveDescription()" />
        </div>
      } @else {
        <div class="ms-description-view" (click)="startEditDescription()">
          @if (detail()?.description) {
            <markdown [data]="detail()?.description" />
          } @else {
            <span class="ms-placeholder">Click to add description…</span>
          }
        </div>
      }
    </section>

    <!-- ── Success Criteria ── -->
    <section class="md-section">
      <div class="ms-section-header ms-section-header--clickable" (click)="criteriaExpanded.set(!criteriaExpanded())">
        <div style="display:flex; align-items:center; gap:0.4rem;">
          <span class="md-label" style="margin-bottom:0;">Success Criteria</span>
          @if (criteria().length > 0) {
            <span class="ms-badge">{{ checkedCriteriaCount() }}/{{ criteria().length }}</span>
          }
        </div>
        <i class="pi ms-collapse-icon" [class.pi-chevron-down]="criteriaExpanded()" [class.pi-chevron-right]="!criteriaExpanded()"></i>
      </div>
      @if (criteriaExpanded()) {
        @for (c of criteria(); track c.id) {
          <div class="ms-criterion">
            <p-checkbox [binary]="true" [ngModel]="c.checked" (ngModelChange)="toggleCriterion(c.id, $event)" />
            @if (editingCriterionId() === c.id) {
              <input pInputText
                [ngModel]="editingCriterionText()"
                (ngModelChange)="editingCriterionText.set($event)"
                (keydown.enter)="saveCriterionEdit(c.id)"
                (keydown.escape)="editingCriterionId.set(null)"
                (blur)="saveCriterionEdit(c.id)"
                style="flex:1; font-size:0.875rem;" />
            } @else {
              <span class="ms-criterion-text" [class.ms-criterion-done]="c.checked"
                (dblclick)="startEditCriterion(c)">{{ c.text }}</span>
              <div class="ms-criterion-actions">
                <p-button icon="pi pi-pencil" [text]="true" size="small" (onClick)="startEditCriterion(c); $event.stopPropagation()" />
                <p-button icon="pi pi-trash" [text]="true" size="small" severity="danger" (onClick)="deleteCriterion(c.id); $event.stopPropagation()" />
              </div>
            }
          </div>
        } @empty {
          <p class="ms-empty">No criteria defined yet.</p>
        }
        <div class="ms-criterion-add">
          <input pInputText
            [ngModel]="newCriterion()"
            (ngModelChange)="newCriterion.set($event)"
            (keydown.enter)="addCriterion()"
            placeholder="Add criterion and press Enter…"
            style="flex:1;" />
          <p-button label="Add" size="small" (onClick)="addCriterion()" [disabled]="!newCriterion().trim()" />
        </div>
      }
    </section>

    <!-- ── Custom Fields ── -->
    @if (definitions().length > 0) {
      <section class="md-section">
        <span class="md-label">Custom Fields</span>
        @for (def of definitions(); track def.id) {
          <div class="ms-cf-field">
            <label class="ms-cf-label">{{ def.name }}</label>
            @switch (def.field_type) {
              @case ('text') {
                <input pInputText
                  [ngModel]="cfValue(def.id)"
                  (ngModelChange)="setCfDraft(def.id, $event)"
                  (blur)="saveCustomField(def)"
                  style="width:100%;" />
              }
              @case ('markdown') {
                <textarea pTextarea
                  [ngModel]="cfValue(def.id)"
                  (ngModelChange)="setCfDraft(def.id, $event)"
                  (blur)="saveCustomField(def)"
                  rows="3" style="width:100%;"></textarea>
              }
              @case ('number') {
                <p-inputnumber
                  [ngModel]="cfNumberValue(def.id)"
                  (ngModelChange)="setCfDraft(def.id, String($event ?? ''))"
                  (onBlur)="saveCustomField(def)" />
              }
              @case ('range') {
                <input pInputText
                  [ngModel]="cfValue(def.id)"
                  (ngModelChange)="setCfDraft(def.id, $event)"
                  (blur)="saveCustomField(def)"
                  placeholder='{"min":0,"max":10}' style="width:100%;" />
              }
              @case ('select') {
                <p-select
                  [options]="def.options ?? []"
                  [ngModel]="cfValue(def.id)"
                  (ngModelChange)="setCfDraft(def.id, $event); saveCustomField(def)"
                  [showClear]="true"
                  [style]="{width:'100%'}" />
              }
              @case ('multi_select') {
                <p-multiselect
                  [options]="def.options ?? []"
                  [ngModel]="cfMultiValue(def.id)"
                  (ngModelChange)="setCfMultiDraft(def.id, $event); saveCustomField(def)"
                  [style]="{width:'100%'}" />
              }
            }
          </div>
        }
      </section>
    }

    <!-- ── Tasks ── -->
    <section class="md-section">
      <div class="ms-section-header">
        <span class="md-label">Tasks</span>
        @if (tasks().length > 0) {
          <span class="ms-badge">{{ tasks().length }}</span>
        }
      </div>
      @for (t of tasks(); track t.id) {
        <div class="ms-task-row">
          <p-tag
            [value]="taskStatusLabel(t.status)"
            [severity]="taskStatusSeverity(t.status)"
            [style]="taskStatusStyle(t.status) ?? {'flex-shrink': '0'}"
            style="flex-shrink:0;" />
          <span class="ms-task-title">{{ t.title }}</span>
        </div>
      } @empty {
        <p class="ms-empty">No tasks assigned to this milestone.</p>
      }
    </section>
  `,
  styles: [`
    :host { display: block; padding: 0 0 2rem; }

    /* ── Header ── */
    .ms-header { padding: 0.25rem 0 0.75rem; }
    .ms-name-row {
      display: flex; align-items: center; gap: 0.5rem;
      cursor: pointer; padding: 0.25rem 0.25rem; border-radius: 6px;
      transition: background 0.12s ease;
    }
    .ms-name-row:hover { background: color-mix(in srgb, var(--p-primary-color) 8%, transparent); }
    .ms-name-row:hover .ms-name-edit-hint { opacity: 1; }
    .ms-name {
      margin: 0; font-size: 1.2rem; font-weight: 600; line-height: 1.35; flex: 1;
    }
    .ms-name-edit-hint {
      font-size: 0.75rem; color: var(--p-text-muted-color);
      opacity: 0; transition: opacity 0.15s ease; flex-shrink: 0;
    }
    .ms-name-edit { display: flex; align-items: center; gap: 0.5rem; }

    /* ── Meta bar ── */
    .ms-meta-bar {
      display: flex; align-items: center; gap: 0.75rem; flex-wrap: wrap;
      padding: 0.25rem 0;
      border-bottom: 1px solid var(--p-surface-200);
      margin-bottom: 1.25rem;
      padding-bottom: 0.75rem;
    }
    .ms-meta-item { display: flex; align-items: center; gap: 0.4rem; }
    .ms-meta-icon { font-size: 0.75rem; color: var(--p-text-muted-color); }
    .ms-meta-sep { width: 1px; height: 1.1rem; background: var(--p-surface-200); }

    /* ── Progress ── */
    .ms-progress-block { margin-bottom: 1.25rem; }
    .ms-progress-header {
      display: flex; align-items: center; justify-content: space-between; margin-bottom: 0.35rem;
    }
    .ms-progress-pct {
      font-size: 0.8rem; font-weight: 700; color: var(--p-primary-color);
    }
    .ms-progress-sub { font-size: 0.78rem; color: var(--p-text-muted-color); margin-top: 0.3rem; }

    /* ── Sections ── */
    .md-section { margin-bottom: 1.25rem; }
    .md-label {
      display: block; margin-bottom: 0.375rem; text-transform: uppercase;
      font-size: 0.68rem; color: var(--p-text-muted-color); letter-spacing: 0.07em; font-weight: 600;
    }
    .ms-section-header {
      display: flex; align-items: center; justify-content: space-between; margin-bottom: 0.35rem;
    }
    .ms-section-header--clickable {
      cursor: pointer; padding: 0.2rem 0.35rem; margin: 0 -0.35rem 0.35rem;
      border-radius: 6px; transition: background 0.12s ease;
    }
    .ms-section-header--clickable:hover {
      background: color-mix(in srgb, var(--p-primary-color) 8%, transparent);
    }
    .ms-collapse-icon { font-size: 0.7rem; color: var(--p-text-muted-color); transition: transform 0.15s ease; }

    /* ── Description ── */
    .ms-description-view {
      cursor: pointer; min-height: 2.5rem; padding: 0.5rem 0.6rem;
      border: 1px dashed var(--p-surface-300); border-radius: 6px;
      transition: border-color 0.15s ease;
    }
    .ms-description-view:hover { border-color: var(--p-primary-color); }
    .ms-edit-actions { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 0.4rem; }

    /* ── Criteria ── */
    .ms-criterion {
      display: flex; align-items: center; gap: 0.5rem;
      padding: 0.3rem 0.35rem; border-radius: 6px;
      transition: background 0.12s ease;
    }
    .ms-criterion:hover {
      background: color-mix(in srgb, var(--p-primary-color) 8%, transparent);
    }
    .ms-criterion:hover .ms-criterion-actions { opacity: 1; }
    .ms-criterion-text {
      flex: 1; font-size: 0.875rem;
      color: var(--p-text-color); line-height: 1.4;
      user-select: none;
    }
    .ms-criterion-done { text-decoration: line-through; opacity: 0.5; }
    .ms-criterion-actions {
      display: flex; align-items: center; gap: 0; flex-shrink: 0;
      opacity: 0; transition: opacity 0.15s ease;
    }
    @media (hover: none) { .ms-criterion-actions { opacity: 1; } }
    .ms-criterion-add { display: flex; gap: 0.5rem; margin-top: 0.6rem; }

    /* ── Custom fields ── */
    .ms-cf-field { margin-bottom: 0.8rem; }
    .ms-cf-label {
      display: block; font-size: 0.78rem; font-weight: 500;
      color: var(--p-text-muted-color); margin-bottom: 0.25rem;
    }

    /* ── Tasks ── */
    .ms-task-row {
      display: flex; align-items: center; gap: 0.6rem;
      padding: 0.35rem 0.25rem;
      border-bottom: 1px solid var(--p-surface-100); font-size: 0.875rem;
    }
    .ms-task-row:last-child { border-bottom: none; }
    .ms-task-title { flex: 1; }

    /* ── Badges & utils ── */
    .ms-badge {
      font-size: 0.72rem; font-weight: 700; font-variant-numeric: tabular-nums;
      background: color-mix(in srgb, var(--p-primary-color) 15%, transparent);
      color: var(--p-primary-color);
      padding: 0.1rem 0.45rem; border-radius: 10px;
    }
    .ms-empty { font-size: 0.85rem; color: var(--p-text-muted-color); font-style: italic; margin: 0.25rem 0; }
    .ms-placeholder { color: var(--p-text-muted-color); font-style: italic; font-size: 0.875rem; }
    .ms-clickable { cursor: pointer; }
  `],
})
export class MilestoneDetailComponent implements OnInit {
  readonly milestoneId = input.required<string>();
  readonly updated = output<void>();

  private readonly milestoneService = inject(MilestoneService);
  private readonly customFieldService = inject(CustomFieldService);
  private readonly taskService = inject(TaskService);
  private readonly destroyRef = inject(DestroyRef);

  readonly detail = signal<MilestoneDetail | null>(null);
  readonly definitions = signal<CustomFieldDefinition[]>([]);
  readonly tasks = signal<Task[]>([]);

  readonly editingName = signal(false);
  readonly nameDraft = signal('');
  readonly editingDescription = signal(false);
  readonly descriptionDraft = signal('');
  readonly dueDateDraft = signal<Date | null>(null);
  readonly criteria = signal<CriterionItem[]>([]);
  readonly newCriterion = signal('');
  readonly editingCriterionId = signal<string | null>(null);
  readonly editingCriterionText = signal('');
  readonly criteriaExpanded = signal(true);
  readonly cfDrafts = signal<Record<string, string>>({});

  readonly statusOptions: { label: string; value: MilestoneStatus }[] = [
    { label: 'Planning', value: 'planning' },
    { label: 'Active', value: 'active' },
    { label: 'On Hold', value: 'on_hold' },
    { label: 'Closed', value: 'closed' },
    { label: 'Cancelled', value: 'cancelled' },
  ];

  readonly checkedCriteriaCount = computed(() => this.criteria().filter(c => c.checked).length);

  readonly progressPercent = computed(() => {
    const d = this.detail();
    if (!d || d.task_count === 0) return 0;
    return Math.round((d.completed_task_count / d.task_count) * 100);
  });

  readonly String = String;

  constructor() {
    effect(() => {
      const id = this.milestoneId();
      if (id) this.loadAll();
    });
  }

  ngOnInit(): void { /* effect handles initial load */ }

  private loadAll(): void {
    const id = this.milestoneId();
    this.milestoneService.getDetail(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(d => {
        this.detail.set(d);
        this.criteria.set(d.criteria ?? []);
        this.dueDateDraft.set(d.due_date ? new Date(d.due_date) : null);
        const drafts: Record<string, string> = {};
        for (const v of d.custom_fields ?? []) drafts[v.field_id] = v.value;
        this.cfDrafts.set(drafts);
        this.customFieldService.listForProject(d.project_id, 'milestone')
          .pipe(takeUntilDestroyed(this.destroyRef))
          .subscribe(defs => this.definitions.set(defs));
        this.taskService.list({ project_id: d.project_id, milestone_id: d.id, limit: 200 })
          .pipe(takeUntilDestroyed(this.destroyRef))
          .subscribe(resp => this.tasks.set(resp.data));
      });
  }

  // ── Name ──
  startEditName(): void {
    this.nameDraft.set(this.detail()?.name ?? '');
    this.editingName.set(true);
  }
  saveName(): void {
    const name = this.nameDraft().trim();
    const cur = this.detail();
    if (!cur || !name || name === cur.name) { this.editingName.set(false); return; }
    this.milestoneService.update(cur.id, { name })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(m => {
        this.detail.update(d => d ? { ...d, name: m.name } : d);
        this.editingName.set(false);
        this.updated.emit();
      });
  }

  // ── Status ──
  saveStatus(newStatus: MilestoneStatus): void {
    const cur = this.detail();
    if (!cur || newStatus === cur.status) return;
    this.milestoneService.update(cur.id, { status: newStatus })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(m => {
        this.detail.update(d => d ? { ...d, status: m.status } : d);
        this.updated.emit();
      });
  }
  statusLabel(status: string): string {
    const map: Record<string, string> = {
      planning: 'Planning', active: 'Active', on_hold: 'On Hold',
      closed: 'Closed', cancelled: 'Cancelled',
    };
    return map[status] ?? status;
  }
  statusSeverity(status: string): Severity {
    const map: Record<string, Severity> = {
      planning: 'info', active: 'success', on_hold: 'warn',
      closed: 'secondary', cancelled: 'danger',
    };
    return map[status] ?? 'secondary';
  }

  // ── Due date ──
  onDueDateChange(d: Date | null): void {
    this.dueDateDraft.set(d);
    const cur = this.detail();
    if (!cur) return;
    const payload: MilestoneUpdatePayload = { due_date: d ? d.toISOString() : null };
    this.milestoneService.update(cur.id, payload)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(m => {
        this.detail.update(x => x ? { ...x, due_date: m.due_date } : x);
        this.updated.emit();
      });
  }

  // ── Description ──
  startEditDescription(): void {
    this.descriptionDraft.set(this.detail()?.description ?? '');
    this.editingDescription.set(true);
  }
  saveDescription(): void {
    const cur = this.detail();
    if (!cur) return;
    const desc = this.descriptionDraft();
    if (desc === cur.description) { this.editingDescription.set(false); return; }
    this.milestoneService.update(cur.id, { description: desc })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(m => {
        this.detail.update(d => d ? { ...d, description: m.description } : d);
        this.editingDescription.set(false);
        this.updated.emit();
      });
  }

  // ── Criteria ──
  private saveCriteriaArray(arr: CriterionItem[]): void {
    const cur = this.detail();
    if (!cur) return;
    this.criteria.set(arr);
    this.milestoneService.update(cur.id, { criteria: arr })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.updated.emit());
  }
  toggleCriterion(id: string, checked: boolean): void {
    this.saveCriteriaArray(this.criteria().map(c => c.id === id ? { ...c, checked } : c));
  }
  addCriterion(): void {
    const text = this.newCriterion().trim();
    if (!text) return;
    this.newCriterion.set('');
    this.saveCriteriaArray([...this.criteria(), { id: crypto.randomUUID(), text, checked: false }]);
  }
  deleteCriterion(id: string): void {
    this.saveCriteriaArray(this.criteria().filter(c => c.id !== id));
  }
  startEditCriterion(c: CriterionItem): void {
    this.editingCriterionId.set(c.id);
    this.editingCriterionText.set(c.text);
  }
  saveCriterionEdit(id: string): void {
    const text = this.editingCriterionText().trim();
    this.editingCriterionId.set(null);
    if (!text) return;
    const current = this.criteria().find(c => c.id === id);
    if (!current || text === current.text) return;
    this.saveCriteriaArray(this.criteria().map(c => c.id === id ? { ...c, text } : c));
  }

  // ── Custom fields ──
  cfValue(fieldId: string): string { return this.cfDrafts()[fieldId] ?? ''; }
  cfNumberValue(fieldId: string): number | null {
    const v = this.cfDrafts()[fieldId];
    if (v === undefined || v === '') return null;
    const n = Number(v);
    return Number.isFinite(n) ? n : null;
  }
  cfMultiValue(fieldId: string): string[] {
    const v = this.cfDrafts()[fieldId];
    if (!v) return [];
    try { return JSON.parse(v); } catch { return []; }
  }
  setCfDraft(fieldId: string, value: string): void {
    this.cfDrafts.update(d => ({ ...d, [fieldId]: value }));
  }
  setCfMultiDraft(fieldId: string, values: string[]): void {
    this.cfDrafts.update(d => ({ ...d, [fieldId]: JSON.stringify(values) }));
  }
  saveCustomField(def: CustomFieldDefinition): void {
    const cur = this.detail();
    if (!cur) return;
    const value = this.cfDrafts()[def.id] ?? '';
    if (def.field_type === 'number' && value === '') return;
    if (def.field_type === 'range') {
      try { JSON.parse(value); } catch { return; }
    }
    this.milestoneService.setCustomFields(cur.id, [{ field_id: def.id, value }])
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({ next: () => this.updated.emit() });
  }

  // ── Task status helpers ──
  taskStatusLabel(status: string): string {
    const map: Record<string, string> = {
      backlog: 'Backlog', todo: 'Todo', in_progress: 'In Progress', in_review: 'In Review',
      changes_requested: 'Changes Requested', approved: 'Approved',
      done: 'Done', cancelled: 'Cancelled',
    };
    return map[status] ?? status;
  }
  taskStatusSeverity(status: string): Severity {
    const map: Record<string, Severity> = {
      backlog: 'secondary', todo: 'info', in_progress: 'warn', in_review: 'contrast',
      changes_requested: 'warn', approved: 'info',
      done: 'success', cancelled: 'danger',
    };
    return map[status] ?? 'secondary';
  }
  taskStatusStyle(status: string): Record<string, string> | null {
    switch (status) {
      case 'in_review': return { background: '#8b5cf6', color: 'white' };
      case 'changes_requested': return { background: '#f97316', color: 'white' };
      case 'approved': return { background: '#06b6d4', color: 'white' };
      default: return null;
    }
  }
}
