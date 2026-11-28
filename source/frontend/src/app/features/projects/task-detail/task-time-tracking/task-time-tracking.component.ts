import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { DatePipe } from '@angular/common';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { ButtonModule } from 'primeng/button';
import { DialogModule } from 'primeng/dialog';
import { InputTextModule } from 'primeng/inputtext';
import { InputNumberModule } from 'primeng/inputnumber';
import { ConfirmDialogModule } from 'primeng/confirmdialog';
import { ConfirmationService, MessageService } from 'primeng/api';
import { TaskTimeEntryService } from '../../../../core/services/task-time-entry.service';
import { TaskTimeEntry, TaskTimeSummary } from '../../../../core/models/task-time-entry.model';

@Component({
  selector: 'app-task-time-tracking',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ButtonModule,
    DialogModule,
    InputTextModule,
    InputNumberModule,
    ConfirmDialogModule,
    ReactiveFormsModule,
    DatePipe,
  ],
  providers: [ConfirmationService],
  styles: [`
    :host { display: block; margin: 1rem 0; }
    .time-header { display: flex; align-items: center; gap: 0.75rem; padding: 0.5rem 0; border-bottom: 1px solid var(--p-surface-200); }
    .time-total { font-weight: 600; }
    .entry-row { display: flex; align-items: flex-start; gap: 0.5rem; padding: 0.5rem 0; border-bottom: 1px solid var(--p-surface-100); font-size: 0.875rem; }
    .entry-duration { min-width: 60px; font-weight: 500; }
    .entry-meta { flex: 1; color: var(--p-text-muted-color); font-size: 0.8rem; }
    .entry-note { color: var(--p-text-color); }
    .entry-actions { display: flex; gap: 0.25rem; margin-left: auto; }
    .empty-state { color: var(--p-text-muted-color); font-size: 0.875rem; padding: 0.75rem 0; }
  `],
  template: `
    <!-- Header row -->
    <div class="time-header">
      <span class="time-total">Time tracked: {{ formatDuration(total()) }}</span>
      @if (expanded()) {
        <p-button
          icon="pi pi-plus"
          label="Add time"
          size="small"
          [outlined]="true"
          (onClick)="openAddDialog()"
        />
      }
      <p-button
        [icon]="expanded() ? 'pi pi-chevron-up' : 'pi pi-chevron-down'"
        size="small"
        [text]="true"
        (onClick)="expanded.set(!expanded())"
        [style]="{'margin-left': 'auto'}"
      />
    </div>

    <!-- Entry list -->
    @if (expanded()) {
      @if (loading()) {
        <div class="empty-state">Loading...</div>
      } @else if (summary() && summary()!.entries.length > 0) {
        @for (entry of summary()!.entries; track entry.id) {
          <div class="entry-row">
            <span class="entry-duration">{{ formatDuration(entry.duration_minutes) }}</span>
            <div style="flex: 1;">
              <div class="entry-meta">
                <i [class]="sourceIcon(entry)" style="font-size: 0.75rem;"></i>
                {{ phaseLabel(entry) }} ·
                {{ entry.token_name ?? (entry.created_by === 'user' ? 'user' : 'agent') }}
                @if (!isManual(entry) && entry.started_at && entry.ended_at) {
                  · {{ entry.started_at | date:'dd.MM HH:mm' }} → {{ entry.ended_at | date:'HH:mm' }}
                }
              </div>
              @if (isManual(entry) && entry.note) {
                <div class="entry-note">{{ entry.note }}</div>
              }
            </div>
            @if (isManual(entry)) {
              <div class="entry-actions">
                <p-button icon="pi pi-pencil" size="small" [text]="true" (onClick)="openEditDialog(entry)" />
                <p-button icon="pi pi-trash" size="small" [text]="true" severity="danger" (onClick)="confirmDelete(entry)" />
              </div>
            }
          </div>
        }
      } @else {
        <div class="empty-state">No time tracked yet.</div>
      }
    }

    <!-- Add/Edit Dialog -->
    <p-dialog
      [(visible)]="dialogVisible"
      [header]="editingEntry() ? 'Edit time entry' : 'Add time entry'"
      [modal]="true"
      [style]="{ width: '380px' }"
    >
      <form [formGroup]="entryForm" (ngSubmit)="submitDialog()" style="display: flex; flex-direction: column; gap: 1rem; padding-top: 0.5rem;">
        <div>
          <label style="display: block; margin-bottom: 0.25rem; font-size: 0.875rem;">Duration (minutes)</label>
          <p-inputnumber
            formControlName="duration_minutes"
            [min]="1"
            [showButtons]="false"
            style="width: 100%;"
          />
          @if (entryForm.get('duration_minutes')?.invalid && entryForm.get('duration_minutes')?.touched) {
            <small style="color: var(--p-red-500);">Duration must be at least 1 minute.</small>
          }
        </div>
        <div>
          <label style="display: block; margin-bottom: 0.25rem; font-size: 0.875rem;">Note (optional)</label>
          <input pInputText formControlName="note" style="width: 100%;" />
        </div>
        <div style="display: flex; gap: 0.5rem; justify-content: flex-end; margin-top: 0.5rem;">
          <p-button label="Cancel" severity="secondary" [outlined]="true" (onClick)="closeDialog()" />
          <p-button type="submit" label="Save" [disabled]="entryForm.invalid" />
        </div>
      </form>
    </p-dialog>

    <!-- Confirm delete -->
    <p-confirmdialog key="timeEntryConfirm" />
  `,
})
export class TaskTimeTrackingComponent implements OnInit {
  readonly taskId = input.required<string>();
  readonly initialSummary = input<TaskTimeSummary | null>(null);

  private readonly svc = inject(TaskTimeEntryService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly messageService = inject(MessageService);
  private readonly confirmationService = inject(ConfirmationService);
  private readonly fb = inject(FormBuilder);

  readonly summary = signal<TaskTimeSummary | null>(null);
  readonly expanded = signal(false);
  readonly loading = signal(false);
  readonly total = computed(() => this.summary()?.total_minutes ?? 0);

  dialogVisible = false;
  readonly editingEntry = signal<TaskTimeEntry | null>(null);

  readonly entryForm = this.fb.nonNullable.group({
    duration_minutes: [0, [Validators.required, Validators.min(1)]],
    note: [''],
  });

  ngOnInit(): void {
    const seed = this.initialSummary();
    if (seed) {
      this.summary.set(seed);
      return;
    }
    this.loadSummary();
  }

  private loadSummary(): void {
    this.loading.set(true);
    this.svc.getSummary(this.taskId())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: s => {
          this.summary.set(s);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
  }

  openAddDialog(): void {
    this.editingEntry.set(null);
    this.entryForm.reset({ duration_minutes: 0, note: '' });
    this.dialogVisible = true;
  }

  openEditDialog(entry: TaskTimeEntry): void {
    this.editingEntry.set(entry);
    this.entryForm.reset({ duration_minutes: entry.duration_minutes, note: entry.note });
    this.dialogVisible = true;
  }

  closeDialog(): void {
    this.dialogVisible = false;
    this.editingEntry.set(null);
  }

  submitDialog(): void {
    if (this.entryForm.invalid) return;

    const { duration_minutes, note } = this.entryForm.getRawValue();
    const editing = this.editingEntry();

    if (editing) {
      this.svc.update(editing.id, { duration_minutes, note })
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: () => {
            this.messageService.add({ severity: 'success', summary: 'Updated', detail: 'Time entry updated' });
            this.closeDialog();
            this.loadSummary();
          },
          error: () => this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to update time entry' }),
        });
    } else {
      this.svc.add(this.taskId(), { duration_minutes, note: note || undefined })
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: () => {
            this.messageService.add({ severity: 'success', summary: 'Added', detail: 'Time entry added' });
            this.closeDialog();
            this.loadSummary();
          },
          error: () => this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to add time entry' }),
        });
    }
  }

  confirmDelete(entry: TaskTimeEntry): void {
    this.confirmationService.confirm({
      key: 'timeEntryConfirm',
      message: 'Delete this time entry?',
      accept: () => {
        this.svc.delete(entry.id)
          .pipe(takeUntilDestroyed(this.destroyRef))
          .subscribe({
            next: () => {
              this.messageService.add({ severity: 'success', summary: 'Deleted', detail: 'Time entry deleted' });
              this.loadSummary();
            },
            error: () => this.messageService.add({ severity: 'error', summary: 'Error', detail: 'Failed to delete time entry' }),
          });
      },
    });
  }

  formatDuration(min: number): string {
    if (min < 60) return `${min}min`;
    const h = Math.floor(min / 60);
    const m = min % 60;
    return m === 0 ? `${h}h` : `${h}h ${m}min`;
  }

  isManual(entry: TaskTimeEntry): boolean {
    return entry.source === 'manual';
  }

  phaseLabel(entry: TaskTimeEntry): string {
    switch (entry.source) {
      case 'manual':     return 'Manual';
      case 'auto_dev':   return 'Auto (Dev)';
      case 'auto_cr':    return 'Auto (CR)';
      case 'auto_merge': return 'Auto (Merge)';
      default: {
        const _exhaustive: never = entry.source;
        throw new Error(`Unhandled time entry source: ${_exhaustive}`);
      }
    }
  }

  sourceIcon(entry: TaskTimeEntry): string {
    return entry.source === 'manual' ? 'pi pi-user' : 'pi pi-clock';
  }
}
