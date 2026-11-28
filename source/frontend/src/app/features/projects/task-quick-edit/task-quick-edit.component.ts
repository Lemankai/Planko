import {
  ChangeDetectionStrategy,
  Component,
  effect,
  inject,
  output,
  input,
  signal,
} from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { TextareaModule } from 'primeng/textarea';
import { SelectModule } from 'primeng/select';
import { Task, TaskPriority, TaskStatus, UpdateTaskRequest } from '../../../core/models/task.model';
import { Milestone } from '../../../core/models/milestone.model';

@Component({
  selector: 'app-task-quick-edit',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ReactiveFormsModule, InputTextModule, TextareaModule, SelectModule, ButtonModule],
  styles: [`
    :host {
      display: flex;
      flex-direction: column;
      gap: 1rem;
      height: 100%;
    }
    .quick-edit-form {
      display: flex;
      flex-direction: column;
      gap: 1rem;
      flex: 1;
    }
    .form-field {
      display: flex;
      flex-direction: column;
      gap: 0.375rem;
    }
    .form-field label {
      text-transform: uppercase;
      color: var(--p-text-muted-color);
      font-size: 0.75rem;
      letter-spacing: 0.05em;
      font-weight: 500;
    }
    .form-row {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 1rem;
    }
    .form-actions {
      display: flex;
      justify-content: flex-end;
      gap: 0.5rem;
      border-top: 1px solid var(--p-surface-200);
      padding-top: 1rem;
      margin-top: auto;
    }
  `],
  template: `
    <div class="quick-edit-form" [formGroup]="form">
      <div class="form-field">
        <label for="qe-title">Title</label>
        <input id="qe-title" pInputText formControlName="title" style="width: 100%;" />
      </div>

      <div class="form-field">
        <label for="qe-desc">Description (Markdown)</label>
        <textarea id="qe-desc" pTextarea formControlName="description" rows="6" style="width: 100%;"></textarea>
      </div>

      <div class="form-row">
        <div class="form-field">
          <label for="qe-status">Status</label>
          <p-select id="qe-status" formControlName="status" [options]="statusOptions" optionLabel="label" optionValue="value" style="width: 100%;" />
        </div>
        <div class="form-field">
          <label for="qe-priority">Priority</label>
          <p-select id="qe-priority" formControlName="priority" [options]="priorityOptions" optionLabel="label" optionValue="value" style="width: 100%;" />
        </div>
      </div>

      <div class="form-field">
        <label for="qe-milestone">Milestone</label>
        <p-select id="qe-milestone" formControlName="milestone_id" [options]="milestoneSelectOptions()" optionLabel="label" optionValue="value" [showClear]="true" style="width: 100%;" />
      </div>
    </div>

    <div class="form-actions">
      <p-button label="Cancel" severity="secondary" (onClick)="onCancel()" />
      <p-button label="Save" icon="pi pi-check" (onClick)="onSave()" [disabled]="form.invalid" [loading]="saving()" />
    </div>
  `,
})
export class TaskQuickEditComponent {
  // TODO: Add custom field support (including diff type) — currently only supports title/status/priority quick edits
  readonly task = input.required<Task>();
  readonly milestones = input<Milestone[]>([]);
  readonly saved = output<UpdateTaskRequest>();
  readonly cancelled = output<void>();
  readonly saving = signal(false);

  private readonly fb = inject(FormBuilder);

  readonly form = this.fb.nonNullable.group({
    title: ['', Validators.required],
    description: [''],
    status: ['todo' as TaskStatus],
    priority: ['medium' as TaskPriority],
    milestone_id: ['' as string],
  });

  readonly statusOptions: { label: string; value: TaskStatus }[] = [
    { label: 'Backlog', value: 'backlog' },
    { label: 'Todo', value: 'todo' },
    { label: 'In Progress', value: 'in_progress' },
    { label: 'In Review', value: 'in_review' },
    { label: 'Changes Requested', value: 'changes_requested' },
    { label: 'Approved', value: 'approved' },
    { label: 'Done', value: 'done' },
    { label: 'Cancelled', value: 'cancelled' },
  ];

  readonly priorityOptions: { label: string; value: TaskPriority }[] = [
    { label: 'Urgent', value: 'urgent' },
    { label: 'High', value: 'high' },
    { label: 'Medium', value: 'medium' },
    { label: 'Low', value: 'low' },
    { label: 'None', value: 'none' },
  ];

  milestoneSelectOptions = () => {
    return [
      { label: 'None', value: '' },
      ...this.milestones().map(m => ({ label: m.name, value: m.id })),
    ];
  };

  constructor() {
    effect(() => {
      const t = this.task();
      this.form.patchValue({
        title: t.title,
        description: t.description,
        status: t.status,
        priority: t.priority,
        milestone_id: t.milestone_id ?? '',
      });
    });
  }

  onSave(): void {
    if (this.form.invalid) return;
    const v = this.form.getRawValue();
    const req: UpdateTaskRequest = {
      title: v.title,
      description: v.description,
      status: v.status,
      priority: v.priority,
      milestone_id: v.milestone_id === '' ? null : v.milestone_id,
    };
    this.saved.emit(req);
  }

  onCancel(): void {
    this.cancelled.emit();
  }
}
