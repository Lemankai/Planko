import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { FormsModule, ReactiveFormsModule, FormBuilder, Validators } from '@angular/forms';
import { switchMap } from 'rxjs/operators';
import { ConfirmationService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { InputNumberModule } from 'primeng/inputnumber';
import { SelectModule } from 'primeng/select';
import { TagModule } from 'primeng/tag';
import { SelectButtonModule } from 'primeng/selectbutton';
import { ConfirmDialogModule } from 'primeng/confirmdialog';
import { SlidePanelComponent } from '../../../shared/components/slide-panel/slide-panel.component';
import { PanelService } from '../../../core/services/panel.service';
import { ChipModule } from 'primeng/chip';
import { CheckboxModule } from 'primeng/checkbox';
import { CustomFieldService } from '../../../core/services/custom-field.service';
import { ProjectService } from '../../../core/services/project.service';
import { CustomFieldDefinition, EntityType } from '../../../core/models/custom-field.model';
import { ProjectWithTaskCount } from '../../../core/models/project.model';

@Component({
  selector: 'app-custom-fields',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    ReactiveFormsModule,
    ButtonModule,
    InputTextModule,
    InputNumberModule,
    SelectModule,
    TagModule,
    SelectButtonModule,
    ConfirmDialogModule,
    ChipModule,
    CheckboxModule,
    SlidePanelComponent,
  ],
  providers: [ConfirmationService],
  template: `
    <div class="page-header">
      <h2>Custom Fields</h2>
      <div style="display: flex; gap: 0.5rem;">
        <p-button label="Copy from Project" icon="pi pi-copy" severity="secondary" (onClick)="openCopyDialog()" />
        <p-button label="Add Field" icon="pi pi-plus" (onClick)="openCreateDialog()" />
      </div>
    </div>

    <div style="margin-bottom: 1rem;">
      <p-selectButton
        [options]="entityTypeOptions"
        [ngModel]="entityType()"
        (ngModelChange)="onEntityTypeChange($event)"
        optionLabel="label"
        optionValue="value"
        [allowEmpty]="false" />
    </div>

    @if (loading()) {
      <p>Loading...</p>
    } @else {
      <table class="fields-table">
        <thead>
          <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Sort Order</th>
            <th>Kopiuj ✓</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          @for (def of definitions(); track def.id) {
            <tr>
              <td>
                <input
                  pInputText
                  class="inline-input"
                  [ngModel]="getRowEdit(def.id).name"
                  (ngModelChange)="updateRowName(def.id, $event)"
                  [ngModelOptions]="{standalone: true}"
                  (keydown.enter)="saveRow(def.id)"
                />
              </td>
              <td><p-tag [value]="def.field_type" /></td>
              <td>
                <input
                  type="number"
                  class="inline-input inline-input--number"
                  [ngModel]="getRowEdit(def.id).sortOrder"
                  (ngModelChange)="updateRowSortOrder(def.id, +$event)"
                  [ngModelOptions]="{standalone: true}"
                  (keydown.enter)="saveRow(def.id)"
                />
              </td>
              <td>
                <p-checkbox
                  [binary]="true"
                  [ngModel]="def.copy_checked_by_default"
                  (ngModelChange)="patchCopyChecked(def.id, $event)"
                  [ngModelOptions]="{standalone: true}"
                />
              </td>
              <td class="actions-cell">
                @if (isRowDirty(def.id)) {
                  <p-button icon="pi pi-check" [text]="true" size="small" severity="success"
                            [loading]="isSaving(def.id)" (onClick)="saveRow(def.id)" />
                }
                <p-button icon="pi pi-pencil" [text]="true" size="small" (onClick)="openEditDialog(def)" />
                <p-button icon="pi pi-trash" [text]="true" size="small" severity="danger" (onClick)="confirmDelete(def)" />
              </td>
            </tr>
          } @empty {
            <tr>
              <td colspan="5" class="empty-cell">No custom fields defined for this project.</td>
            </tr>
          }
        </tbody>
      </table>
    }

    <p-confirmDialog />

    <app-slide-panel side="right" [isOpen]="copyDialogVisible()" title="Copy Fields from Project" size="sm" (closed)="closeCopyDialog()">
      <div style="display: flex; flex-direction: column; gap: 1rem; padding: 0.5rem 0;">
        <label>Select source project</label>
        <p-select
          [options]="copyProjectOptions()"
          [ngModel]="selectedSourceProjectId()"
          (ngModelChange)="selectedSourceProjectId.set($event)"
          optionLabel="label"
          optionValue="value"
          placeholder="Choose a project..."
          style="width: 100%;"
        />
      </div>
      <div style="display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1.5rem;">
        <p-button label="Cancel" severity="secondary" (onClick)="closeCopyDialog()" />
        <p-button label="Copy" icon="pi pi-copy" [disabled]="!selectedSourceProjectId()" (onClick)="executeCopy()" />
      </div>
    </app-slide-panel>

    <app-slide-panel side="right" [isOpen]="dialogVisible()" [title]="dialogTitle()" size="md" (closed)="closeFieldDialog()">
      <form [formGroup]="form" (ngSubmit)="submitDialog()">
        <div style="display: flex; flex-direction: column; gap: 1rem;">
          <div>
            <label>Name *</label>
            <input pInputText formControlName="name" style="width: 100%;" />
          </div>
          <div>
            <label>Type</label>
            <p-select
              formControlName="field_type"
              [options]="fieldTypeOptions"
              [disabled]="isEditMode()"
              style="width: 100%;"
            />
          </div>
          <div>
            <label>Sort Order</label>
            <p-inputnumber formControlName="sort_order" style="width: 100%;" />
          </div>
          <div style="display: flex; align-items: center; gap: 0.5rem;">
            <p-checkbox formControlName="copy_checked_by_default" [binary]="true" inputId="copy_default" />
            <label for="copy_default">Domyślnie zaznaczone w modal kopiowania</label>
          </div>
          @if (showOptionsSection()) {
            <div>
              <label>Options</label>
              <div style="display: flex; gap: 0.5rem; margin-bottom: 0.5rem;">
                <input
                  pInputText
                  [ngModel]="newOptionText()"
                  (ngModelChange)="newOptionText.set($event)"
                  [ngModelOptions]="{standalone: true}"
                  placeholder="New option..."
                  style="flex: 1;"
                  (keydown.enter)="$event.preventDefault(); addOption()"
                />
                <p-button label="Add" (onClick)="addOption()" [disabled]="!newOptionText()" size="small" />
              </div>
              <div style="display: flex; gap: 0.35rem; flex-wrap: wrap;">
                @for (opt of selectOptions(); track opt; let i = $index) {
                  <p-chip [label]="opt" [removable]="true" (onRemove)="removeOption(i)" />
                } @empty {
                  <span style="color: var(--p-text-muted-color); font-style: italic;">No options added yet.</span>
                }
              </div>
            </div>
          }
        </div>
        <div style="display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1.5rem;">
          <p-button label="Cancel" severity="secondary" (onClick)="closeFieldDialog()" />
          <p-button [label]="isEditMode() ? 'Save' : 'Create'" type="submit" [disabled]="form.invalid" />
        </div>
      </form>
    </app-slide-panel>
  `,
  styles: [`
    :host {
      display: block;
      padding: 1.5rem;
      max-width: 960px;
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

    .fields-table {
      width: 100%;
      border-collapse: collapse;
      background: var(--p-surface-card);
      border-radius: 8px;
      overflow: hidden;
      border: 1px solid var(--p-surface-border);
    }

    .fields-table th,
    .fields-table td {
      padding: 0.75rem 1rem;
      text-align: left;
      border-bottom: 1px solid var(--p-surface-border);
    }

    .fields-table th {
      font-size: 0.75rem;
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--p-text-muted-color);
      background: var(--p-surface-ground);
    }

    .fields-table tbody tr:last-child td {
      border-bottom: none;
    }

    .fields-table tbody tr:hover {
      background: var(--p-surface-hover);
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

    .inline-input {
      width: 100%;
      font-size: 0.875rem;
      padding: 0.25rem 0.5rem;
      border: 1px solid transparent;
      border-radius: 4px;
      background: transparent;
      color: inherit;
    }

    .inline-input:hover,
    .inline-input:focus {
      border-color: var(--p-surface-border);
      background: var(--p-surface-card);
      outline: none;
    }

    .inline-input--number {
      width: 5rem;
    }
  `],
})
export class CustomFieldsComponent implements OnInit {
  private readonly customFieldService = inject(CustomFieldService);
  private readonly projectService = inject(ProjectService);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly confirmationService = inject(ConfirmationService);
  private readonly fb = inject(FormBuilder);
  private readonly panelService = inject(PanelService);

  readonly entityType = signal<EntityType>('task');
  readonly entityTypeOptions = [
    { label: 'Task Fields', value: 'task' as EntityType },
    { label: 'Milestone Fields', value: 'milestone' as EntityType },
  ];

  readonly definitions = signal<CustomFieldDefinition[]>([]);
  readonly loading = signal(false);
  // Inline edit state per row, keyed by definition id
  readonly rowEdits = signal<Map<string, { name: string; sortOrder: number }>>(new Map());
  // IDs of rows currently being PATCHed (drives Save button spinner)
  readonly savingRows = signal<Set<string>>(new Set());
  readonly projectId = signal('');
  readonly projectSlug = signal('');
  readonly dialogVisible = signal(false);
  readonly editingDef = signal<CustomFieldDefinition | null>(null);
  readonly selectOptions = signal<string[]>([]);
  readonly newOptionText = signal('');
  readonly showOptionsSection = signal(false);

  readonly copyDialogVisible = signal(false);
  readonly projects = signal<ProjectWithTaskCount[]>([]);
  readonly selectedSourceProjectId = signal<string | null>(null);

  readonly copyProjectOptions = computed(() =>
    this.projects()
      .filter(p => p.id !== this.projectId())
      .map(p => ({ label: p.name, value: p.id }))
  );

  readonly isEditMode = computed(() => this.editingDef() !== null);
  readonly dialogTitle = computed(() => this.editingDef() ? 'Edit Field' : 'Create Field');

  readonly fieldTypeOptions = [
    { label: 'Text', value: 'text' },
    { label: 'Markdown', value: 'markdown' },
    { label: 'Number', value: 'number' },
    { label: 'Range', value: 'range' },
    { label: 'Select', value: 'select' },
    { label: 'Multi Select', value: 'multi_select' },
    { label: 'Diff', value: 'diff' },
  ];

  readonly form = this.fb.nonNullable.group({
    name: ['', Validators.required],
    field_type: ['text' as string],
    sort_order: [0],
    copy_checked_by_default: [true],
  });

  constructor() {
    // PanelService is a singleton — clean up on destroy so next component mounts cleanly
    this.destroyRef.onDestroy(() => this.panelService.closeAll());

    effect(() => {
      if (!this.panelService.right().isOpen) {
        this.dialogVisible.set(false);
        this.copyDialogVisible.set(false);
      }
    });

    // Update showOptionsSection when field_type form control changes
    this.form.controls.field_type.valueChanges
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(val => {
        if (!this.isEditMode()) {
          this.showOptionsSection.set(val === 'select' || val === 'multi_select');
        }
      });
  }

  ngOnInit(): void {
    this.route.paramMap
      .pipe(
        switchMap(params => {
          const slug = params.get('slug') ?? '';
          this.projectSlug.set(slug);
          return this.projectService.getById(slug);
        }),
        takeUntilDestroyed(this.destroyRef)
      )
      .subscribe(project => {
        this.projectId.set(project.id);
        this.loadDefinitions();
      });
  }

  loadDefinitions(): void {
    this.loading.set(true);
    this.customFieldService
      .listForProject(this.projectId(), this.entityType())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: defs => {
          this.definitions.set(defs);
          const edits = new Map<string, { name: string; sortOrder: number }>();
          defs.forEach(d => edits.set(d.id, { name: d.name, sortOrder: d.sort_order }));
          this.rowEdits.set(edits);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
  }

  getRowEdit(id: string): { name: string; sortOrder: number } {
    return this.rowEdits().get(id) ?? { name: '', sortOrder: 0 };
  }

  updateRowName(id: string, name: string): void {
    const curr = this.rowEdits().get(id);
    if (!curr) return;
    this.rowEdits.update(m => new Map(m).set(id, { ...curr, name }));
  }

  updateRowSortOrder(id: string, sortOrder: number): void {
    const curr = this.rowEdits().get(id);
    if (!curr) return;
    this.rowEdits.update(m => new Map(m).set(id, { ...curr, sortOrder }));
  }

  isRowDirty(id: string): boolean {
    const edit = this.rowEdits().get(id);
    const def = this.definitions().find(d => d.id === id);
    if (!edit || !def) return false;
    return edit.name !== def.name || edit.sortOrder !== def.sort_order;
  }

  isSaving(id: string): boolean {
    return this.savingRows().has(id);
  }

  saveRow(id: string): void {
    if (!this.isRowDirty(id) || this.isSaving(id)) return;
    const edit = this.rowEdits().get(id);
    if (!edit) return;
    this.savingRows.update(s => new Set(s).add(id));
    this.customFieldService
      .update(id, { name: edit.name, sort_order: edit.sortOrder })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: updated => {
          this.definitions.update(defs => defs.map(d => d.id === id ? updated : d));
          this.rowEdits.update(m => new Map(m).set(id, { name: updated.name, sortOrder: updated.sort_order }));
          this.savingRows.update(s => { const n = new Set(s); n.delete(id); return n; });
        },
        error: () => {
          this.savingRows.update(s => { const n = new Set(s); n.delete(id); return n; });
        },
      });
  }

  patchCopyChecked(id: string, value: boolean): void {
    this.customFieldService
      .update(id, { copy_checked_by_default: value })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: updated => {
          this.definitions.update(defs => defs.map(d => d.id === id ? updated : d));
        },
      });
  }

  onEntityTypeChange(newType: EntityType): void {
    this.entityType.set(newType);
    this.loadDefinitions();
  }

  openCopyDialog(): void {
    this.selectedSourceProjectId.set(null);
    this.projectService
      .list()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(ps => {
        this.projects.set(ps);
        this.copyDialogVisible.set(true);
        this.panelService.openRight('Copy Fields from Project', 'sm');
      });
  }

  closeFieldDialog(): void {
    this.dialogVisible.set(false);
    this.panelService.close('right');
  }

  closeCopyDialog(): void {
    this.copyDialogVisible.set(false);
    this.panelService.close('right');
  }

  executeCopy(): void {
    const sourceId = this.selectedSourceProjectId();
    if (!sourceId) return;
    this.customFieldService
      .copyFromProject(this.projectId(), sourceId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.closeCopyDialog();
        this.loadDefinitions();
      });
  }

  openCreateDialog(): void {
    this.editingDef.set(null);
    this.form.reset({ name: '', field_type: 'text', sort_order: 0, copy_checked_by_default: true });
    this.selectOptions.set([]);
    this.newOptionText.set('');
    this.showOptionsSection.set(false);
    this.dialogVisible.set(true);
    this.panelService.openRight('Create Field', 'md');
  }

  openEditDialog(def: CustomFieldDefinition): void {
    this.editingDef.set(def);
    this.form.patchValue({ name: def.name, field_type: def.field_type, sort_order: def.sort_order, copy_checked_by_default: def.copy_checked_by_default });
    this.selectOptions.set(def.options ?? []);
    this.newOptionText.set('');
    this.showOptionsSection.set(def.field_type === 'select' || def.field_type === 'multi_select');
    this.dialogVisible.set(true);
    this.panelService.openRight('Edit Field', 'md');
  }

  addOption(): void {
    const text = this.newOptionText().trim();
    if (text && !this.selectOptions().includes(text)) {
      this.selectOptions.update(arr => [...arr, text]);
    }
    this.newOptionText.set('');
  }

  removeOption(index: number): void {
    this.selectOptions.update(arr => arr.filter((_, i) => i !== index));
  }

  submitDialog(): void {
    if (this.form.invalid) return;

    const { name, field_type, sort_order, copy_checked_by_default } = this.form.getRawValue();
    const options = (field_type === 'select' || field_type === 'multi_select') ? this.selectOptions() : null;

    if (this.isEditMode()) {
      const def = this.editingDef()!;
      this.customFieldService
        .update(def.id, {
          name,
          sort_order,
          options: (def.field_type === 'select' || def.field_type === 'multi_select') ? this.selectOptions() : undefined,
          copy_checked_by_default,
        })
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe(() => {
          this.closeFieldDialog();
          this.loadDefinitions();
        });
    } else {
      this.customFieldService
        .create(this.projectId(), name, field_type, options, sort_order, this.entityType(), copy_checked_by_default)
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe(() => {
          this.closeFieldDialog();
          this.loadDefinitions();
        });
    }
  }

  confirmDelete(def: CustomFieldDefinition): void {
    this.confirmationService.confirm({
      message: `Delete field "${def.name}"? All task values for this field will be permanently deleted.`,
      header: 'Delete Custom Field',
      icon: 'pi pi-exclamation-triangle',
      accept: () => this.deleteDef(def.id),
    });
  }

  deleteDef(id: string): void {
    this.customFieldService
      .delete(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.loadDefinitions());
  }
}
