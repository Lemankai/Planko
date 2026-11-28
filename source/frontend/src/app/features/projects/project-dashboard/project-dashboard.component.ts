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
import { takeUntilDestroyed, toObservable, toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { FormsModule, ReactiveFormsModule, FormBuilder, Validators } from '@angular/forms';
import { DatePipe } from '@angular/common';
import { debounceTime } from 'rxjs/operators';
import { TreeNode, ConfirmationService } from 'primeng/api';
import { SkeletonModule } from 'primeng/skeleton';
import { TreeTableModule } from 'primeng/treetable';
import { SelectModule } from 'primeng/select';
import { MultiSelectModule } from 'primeng/multiselect';
import { TagModule } from 'primeng/tag';
import { ButtonModule } from 'primeng/button';
import { InputTextModule } from 'primeng/inputtext';
import { TextareaModule } from 'primeng/textarea';
import { ConfirmDialogModule } from 'primeng/confirmdialog';
import { DrawerModule } from 'primeng/drawer';
import { TooltipModule } from 'primeng/tooltip';
import { PopoverModule } from 'primeng/popover';
import { Popover } from 'primeng/popover';
import { ProgressBarModule } from 'primeng/progressbar';
import { SlidePanelComponent } from '../../../shared/components/slide-panel/slide-panel.component';
import { PanelService } from '../../../core/services/panel.service';
import { TaskService } from '../../../core/services/task.service';
import { MilestoneService } from '../../../core/services/milestone.service';
import { ProjectService } from '../../../core/services/project.service';
import { LabelService } from '../../../core/services/label.service';
import { Task, TaskListParams, TaskPriority, TaskStatus, UpdateTaskRequest } from '../../../core/models/task.model';
import { TaskQuickEditComponent } from '../task-quick-edit/task-quick-edit.component';
import { MilestoneDetailComponent } from '../milestone-detail/milestone-detail.component';
import { Milestone, MilestoneWithProgress } from '../../../core/models/milestone.model';
import { Label } from '../../../core/models/label.model';
import { Project } from '../../../core/models/project.model';

function toTreeNode(task: Task): TreeNode<Task> {
  return { data: task, children: [], leaf: task.children_count === 0 };
}

@Component({
  selector: 'app-project-dashboard',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    SkeletonModule,
    TreeTableModule,
    SelectModule,
    MultiSelectModule,
    TagModule,
    ButtonModule,
    InputTextModule,
    TextareaModule,
    ConfirmDialogModule,
    SlidePanelComponent,
    DrawerModule,
    TooltipModule,
    PopoverModule,
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    DatePipe,
    TaskQuickEditComponent,
    MilestoneDetailComponent,
    ProgressBarModule,
  ],
  providers: [ConfirmationService],
  styles: [`
    :host { display: block; padding: 1.5rem; }
    .filter-toolbar { display: flex; gap: 0.75rem; align-items: center; margin-bottom: 1rem; flex-wrap: wrap; }
    .filter-mobile-trigger { display: none; }
    .subtask-badge:hover { text-decoration: underline; }

    :host ::ng-deep .p-treetable .p-treetable-tbody > tr > td,
    :host ::ng-deep .p-treetable .p-treetable-thead > tr > th {
      padding: 0.75rem 1rem;
    }

    .status-option:hover {
      background-color: var(--p-surface-100);
    }

    .priority-option:hover {
      background-color: var(--p-surface-100);
    }

    .milestone-option:hover {
      background-color: var(--p-surface-100);
    }

    .milestone-row .ms-actions {
      opacity: 0;
      transition: opacity 0.15s ease;
      display: flex;
      align-items: center;
      gap: 0;
      flex-shrink: 0;
    }
    .milestone-row:hover .ms-actions {
      opacity: 1;
    }
    @media (hover: none) {
      .milestone-row .ms-actions { opacity: 1; }
    }

    @media (max-width: 767px) {
      .hide-mobile { display: none !important; }
      .filter-desktop { display: none !important; }
      .filter-mobile-trigger {
        display: flex;
        gap: 0.75rem;
        margin-bottom: 1rem;
      }
    }

    .quick-edit-icon {
      font-size: 0.875rem;
      color: var(--p-text-muted-color, #94a3b8);
      cursor: pointer;
      opacity: 0;
      margin-left: 0.5rem;
      transition: opacity 0.15s ease, color 0.15s ease;
      vertical-align: middle;
    }
    .quick-edit-icon:hover {
      color: var(--p-primary-color, #818cf8);
    }
    :host ::ng-deep .p-treetable .p-treetable-tbody > tr:hover .quick-edit-icon {
      opacity: 1;
    }
  `],
  templateUrl: './project-dashboard.component.html',
})
export class ProjectDashboardComponent implements OnInit {
  private readonly taskService = inject(TaskService);
  private readonly milestoneService = inject(MilestoneService);
  private readonly projectService = inject(ProjectService);
  private readonly labelService = inject(LabelService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly fb = inject(FormBuilder);
  private readonly confirmationService = inject(ConfirmationService);
  private readonly panelService = inject(PanelService);

  readonly projectSlug = signal('');
  readonly projectId = signal('');
  readonly project = signal<Project | null>(null);
  readonly milestones = signal<MilestoneWithProgress[]>([]);
  readonly loading = signal(false);
  readonly treeNodes = signal<TreeNode<Task>[]>([]);

  // Add Task dialog
  readonly addTaskVisible = signal(false);
  readonly addTaskForm = this.fb.nonNullable.group({
    title: ['', Validators.required],
    status: ['todo'],
    priority: ['medium'],
  });

  readonly filterStatus = signal<string | null>(null);
  readonly filterPriority = signal<string | null>(null);
  readonly filterMilestoneId = signal<string | null>(null);
  readonly filterSearch = signal('');
  readonly filterLabelIds = signal<string[]>([]);

  readonly filtersDrawerVisible = signal(false);

  readonly isArchived = computed(() => this.project()?.status === 'archived');

  readonly hasActiveFilters = computed(() =>
    !!this.filterStatus() || !!this.filterPriority() ||
    !!this.filterMilestoneId() || !!this.filterSearch() ||
    this.filterLabelIds().length > 0
  );

  // Labels state
  readonly labels = signal<Label[]>([]);
  readonly manageLabelsVisible = signal(false);
  readonly newLabelName = signal('');
  readonly newLabelColor = signal('#ef4444');
  readonly editingLabelId = signal<string | null>(null);
  readonly editingLabelName = signal('');
  readonly editingLabelColor = signal('');

  // Edit Project dialog
  readonly editProjectVisible = signal(false);
  readonly editProjectName = signal('');
  readonly editProjectDesc = signal('');
  readonly editProjectSaving = signal(false);

  // Milestones state
  readonly manageMilestonesVisible = signal(false);
  readonly newMilestoneName = signal('');
  readonly editingMilestoneId = signal<string | null>(null);
  readonly editingMilestoneName = signal('');
  readonly milestoneDetailVisible = signal(false);
  readonly selectedMilestoneId = signal<string | null>(null);

  progressPercent(m: MilestoneWithProgress): number {
    if (!m || m.task_count === 0) return 0;
    return Math.round((m.completed_task_count / m.task_count) * 100);
  }

  readonly statusEditRow = signal<Task | null>(null);

  // Quick edit panel
  readonly quickEditVisible = signal(false);
  readonly quickEditTask = signal<Task | null>(null);

  // Subtask expansion state
  readonly expandedSubtasks = signal<Record<string, Task[]>>({});
  readonly loadingSubtasks = signal<Set<string>>(new Set());

  readonly colorPalette = [
    '#ef4444', '#f97316', '#eab308', '#22c55e',
    '#06b6d4', '#3b82f6', '#8b5cf6', '#ec4899',
    '#6b7280', '#000000',
  ];

  readonly statusOptions = [
    { label: 'All', value: null },
    { label: 'Backlog', value: 'backlog' },
    { label: 'Todo', value: 'todo' },
    { label: 'In Progress', value: 'in_progress' },
    { label: 'In Review', value: 'in_review' },
    { label: 'Changes Requested', value: 'changes_requested' },
    { label: 'Approved', value: 'approved' },
    { label: 'Done', value: 'done' },
    { label: 'Cancelled', value: 'cancelled' },
  ];

  readonly statusEditOptions: { label: string; value: TaskStatus }[] = [
    { label: 'Backlog', value: 'backlog' },
    { label: 'Todo', value: 'todo' },
    { label: 'In Progress', value: 'in_progress' },
    { label: 'In Review', value: 'in_review' },
    { label: 'Changes Requested', value: 'changes_requested' },
    { label: 'Approved', value: 'approved' },
    { label: 'Done', value: 'done' },
    { label: 'Cancelled', value: 'cancelled' },
  ];

  readonly priorityOptions = [
    { label: 'All', value: null },
    { label: 'Urgent', value: 'urgent' },
    { label: 'High', value: 'high' },
    { label: 'Medium', value: 'medium' },
    { label: 'Low', value: 'low' },
    { label: 'None', value: 'none' },
  ];

  readonly priorityEditOptions: { label: string; value: TaskPriority }[] = [
    { label: 'Urgent', value: 'urgent' },
    { label: 'High', value: 'high' },
    { label: 'Medium', value: 'medium' },
    { label: 'Low', value: 'low' },
    { label: 'None', value: 'none' },
  ];

  readonly milestoneOptions = computed(() => [
    { label: 'All', value: null },
    ...this.milestones().map(m => ({ label: m.name, value: m.id })),
  ]);

  readonly milestoneEditOptions = computed(() => [
    { label: '— Brak kamienia milowego', value: null as string | null },
    ...this.milestones().map(m => ({ label: m.name, value: m.id as string | null })),
  ]);

  readonly labelOptions = computed(() =>
    this.labels().map(l => ({ label: l.name, value: l.id, color: l.color }))
  );

  // Debounced search to avoid triggering a reload on every keystroke
  private readonly debouncedSearch = toSignal(
    toObservable(this.filterSearch).pipe(debounceTime(300)),
    { initialValue: '' }
  );

  constructor() {
    // PanelService is a singleton — reset stale state from previous navigation
    this.panelService.closeAll();
    this.destroyRef.onDestroy(() => this.panelService.closeAll());

    // Reload tasks whenever filters or debounced search change
    effect(() => {
      this.filterStatus();
      this.filterPriority();
      this.filterMilestoneId();
      this.filterLabelIds();
      this.debouncedSearch();
      if (this.projectId()) {
        this.loadTasks();
      }
    });

    // Sync PanelService close (Escape/backdrop) with local dialog signals
    effect(() => {
      if (!this.panelService.right().isOpen) {
        this.addTaskVisible.set(false);
        this.editProjectVisible.set(false);
        this.manageLabelsVisible.set(false);
        this.manageMilestonesVisible.set(false);
        this.quickEditVisible.set(false);
        this.quickEditTask.set(null);
        this.milestoneDetailVisible.set(false);
        this.selectedMilestoneId.set(null);
      }
    });

    // Sync left panel close (Escape/backdrop) with milestone detail signals
    effect(() => {
      if (!this.panelService.left().isOpen) {
        this.milestoneDetailVisible.set(false);
        this.selectedMilestoneId.set(null);
      }
    });
  }

  ngOnInit(): void {
    this.route.paramMap
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(params => {
        const slug = params.get('slug') ?? '';
        this.projectSlug.set(slug);
        if (slug) {
          this.projectService.getById(slug)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe(p => {
              this.project.set(p);
              // Use UUID for all subsequent API calls
              const uuid = p.id;
              this.projectId.set(uuid);
              this.milestoneService.listForProject(uuid)
                .pipe(takeUntilDestroyed(this.destroyRef))
                .subscribe(ms => this.milestones.set(ms));
              this.labelService.listForProject(uuid)
                .pipe(takeUntilDestroyed(this.destroyRef))
                .subscribe(labels => this.labels.set(labels));
            });
        }
      });
  }

  loadTasks(): void {
    const projectId = this.projectId();
    if (!projectId) return;

    const params: TaskListParams = { project_id: projectId, limit: 200 };
    const status = this.filterStatus();
    const priority = this.filterPriority();
    const milestoneId = this.filterMilestoneId();
    const search = this.debouncedSearch();

    if (status) params.status = status;
    if (priority) params.priority = priority;
    if (milestoneId) params.milestone_id = milestoneId;
    if (search) params.search = search;
    const labelIds = this.filterLabelIds();
    if (labelIds.length > 0) params.label_ids = labelIds;

    this.loading.set(true);
    this.taskService.list(params)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: resp => {
          this.treeNodes.set(resp.data.map(toTreeNode));
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
  }

  clearFilters(): void {
    this.filterStatus.set(null);
    this.filterPriority.set(null);
    this.filterMilestoneId.set(null);
    this.filterSearch.set('');
    this.filterLabelIds.set([]);
  }

  onNodeExpand(event: { node: TreeNode<Task> }): void {
    const node = event.node;
    if (node.children && node.children.length > 0) return;

    const taskId = node.data?.id;
    if (!taskId) return;

    this.taskService.list({ project_id: this.projectId(), parent_id: taskId })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(resp => {
        if (resp.data.length === 0) {
          node.leaf = true;
        } else {
          node.children = resp.data.map(toTreeNode);
        }
        // Trigger OnPush change detection with a new array reference
        this.treeNodes.set([...this.treeNodes()]);
      });
  }

  onStatusChange(rowData: Task, event: { value: TaskStatus }): void {
    this.taskService.update(rowData.id, { status: event.value })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(updated => {
        rowData.status = updated.status;
        this.treeNodes.set([...this.treeNodes()]);
      });
  }

  prioritySeverity(priority: string): 'danger' | 'warn' | 'info' | 'secondary' | 'contrast' | 'success' {
    const map: Record<string, 'danger' | 'warn' | 'info' | 'secondary' | 'contrast'> = {
      urgent: 'danger',
      high: 'warn',
      medium: 'info',
      low: 'secondary',
      none: 'contrast',
    };
    return map[priority] ?? 'secondary';
  }

  statusSeverity(status: string): 'secondary' | 'info' | 'warn' | 'success' | 'danger' | 'contrast' {
    const map: Record<string, 'secondary' | 'info' | 'warn' | 'success' | 'danger' | 'contrast'> = {
      // Task statuses
      backlog: 'secondary',
      todo: 'info',
      in_progress: 'warn',
      in_review: 'contrast',
      changes_requested: 'warn',
      approved: 'info',
      done: 'success',
      cancelled: 'danger',
      // Milestone statuses
      planning: 'info',
      active: 'success',
      on_hold: 'warn',
      closed: 'secondary',
      // open: legacy tolerance
      open: 'success',
    };
    return map[status] ?? 'secondary';
  }

  statusStyle(status: string): Record<string, string> | null {
    switch (status) {
      case 'in_review': return { background: '#8b5cf6', color: 'white' };
      case 'changes_requested': return { background: '#f97316', color: 'white' };
      case 'approved': return { background: '#06b6d4', color: 'white' };
      default: return null;
    }
  }

  statusLabel(status: string): string {
    const map: Record<string, string> = {
      backlog: 'Backlog',
      todo: 'Todo',
      in_progress: 'In Progress',
      in_review: 'In Review',
      changes_requested: 'Changes Requested',
      approved: 'Approved',
      done: 'Done',
      cancelled: 'Cancelled',
    };
    return map[status] ?? status;
  }

  selectStatus(task: Task, status: TaskStatus, popover: Popover): void {
    this.onStatusChange(task, { value: status });
    popover.hide();
    this.statusEditRow.set(null);
  }

  priorityLabel(priority: string): string {
    const map: Record<string, string> = {
      urgent: 'Urgent',
      high: 'High',
      medium: 'Medium',
      low: 'Low',
      none: 'None',
    };
    return map[priority] ?? priority;
  }

  selectPriority(task: Task, priority: TaskPriority, popover: Popover): void {
    this.taskService.update(task.id, { priority })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(updated => {
        task.priority = updated.priority;
        this.treeNodes.set([...this.treeNodes()]);
      });
    popover.hide();
  }

  selectMilestone(task: Task, milestoneId: string | null, popover: Popover): void {
    this.taskService.update(task.id, { milestone_id: milestoneId })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(updated => {
        task.milestone_id = updated.milestone_id;
        this.treeNodes.set([...this.treeNodes()]);
      });
    popover.hide();
  }

  milestoneName(id: string | null): string {
    if (!id) return '';
    return this.milestones().find(m => m.id === id)?.name ?? '';
  }

  openAddTask(): void {
    this.addTaskForm.reset({ title: '', status: 'todo', priority: 'medium' });
    this.panelService.openRight('Add Task', 'sm');
    this.addTaskVisible.set(true);
  }

  closeAddTask(): void {
    this.addTaskVisible.set(false);
    this.panelService.close('right');
  }

  submitAddTask(): void {
    if (this.addTaskForm.invalid) return;
    const { title, status, priority } = this.addTaskForm.getRawValue();
    this.taskService.create({
      project_id: this.projectId(),
      title,
      status: status as TaskStatus,
      priority: priority as TaskPriority,
      description: '',
    }).pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.closeAddTask();
        this.loadTasks();
      });
  }

  openQuickEdit(task: Task): void {
    this.quickEditTask.set(task);
    this.panelService.openRight('Edit: ' + task.title, 'lg');
    this.quickEditVisible.set(true);
  }

  closeQuickEdit(): void {
    this.quickEditVisible.set(false);
    this.quickEditTask.set(null);
    this.panelService.close('right');
  }

  onQuickEditSave(req: UpdateTaskRequest): void {
    const task = this.quickEditTask();
    if (!task) return;
    this.taskService.update(task.id, req)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.closeQuickEdit();
        this.loadTasks();
      });
  }

  confirmDeleteTask(task: Task): void {
    this.confirmationService.confirm({
      message: `Are you sure you want to delete "${task.title}"?`,
      accept: () => {
        this.taskService.delete(task.id)
          .pipe(takeUntilDestroyed(this.destroyRef))
          .subscribe(() => this.loadTasks());
      },
    });
  }

  confirmArchiveProject(): void {
    this.confirmationService.confirm({
      message: 'Are you sure you want to archive this project? This action cannot be undone.',
      accept: () => this.archiveProject(),
    });
  }

  archiveProject(): void {
    this.projectService.archive(this.projectId())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.router.navigate(['/projects']);
      });
  }

  openEditProject(): void {
    const p = this.project();
    this.editProjectName.set(p?.name ?? '');
    this.editProjectDesc.set(p?.description ?? '');
    this.panelService.openRight('Edit Project', 'sm');
    this.editProjectVisible.set(true);
  }

  closeEditProject(): void {
    this.editProjectVisible.set(false);
    this.panelService.close('right');
  }

  saveEditProject(): void {
    const name = this.editProjectName().trim();
    if (!name) return;
    this.editProjectSaving.set(true);
    this.projectService.update(this.projectId(), { name, description: this.editProjectDesc() })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: updated => {
          this.project.set(updated);
          this.closeEditProject();
          this.editProjectSaving.set(false);
        },
        error: () => this.editProjectSaving.set(false),
      });
  }

  openManageLabels(): void {
    this.newLabelName.set('');
    this.newLabelColor.set('#ef4444');
    this.editingLabelId.set(null);
    this.panelService.openRight('Manage Labels', 'lg');
    this.manageLabelsVisible.set(true);
  }

  closeManageLabels(): void {
    this.manageLabelsVisible.set(false);
    this.panelService.close('right');
  }

  createLabel(): void {
    const name = this.newLabelName().trim();
    const color = this.newLabelColor();
    if (!name) return;
    this.labelService.create(this.projectId(), name, color)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.newLabelName.set('');
        this.newLabelColor.set('#ef4444');
        this.reloadLabels();
      });
  }

  startEditLabel(label: Label): void {
    this.editingLabelId.set(label.id);
    this.editingLabelName.set(label.name);
    this.editingLabelColor.set(label.color);
  }

  saveEditLabel(): void {
    const id = this.editingLabelId();
    if (!id) return;
    this.labelService.update(id, this.editingLabelName(), this.editingLabelColor())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingLabelId.set(null);
        this.reloadLabels();
      });
  }

  cancelEditLabel(): void {
    this.editingLabelId.set(null);
  }

  deleteLabel(id: string): void {
    this.labelService.delete(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.reloadLabels());
  }

  private reloadLabels(): void {
    this.labelService.listForProject(this.projectId())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(labels => this.labels.set(labels));
  }

  openMilestoneDetail(m: MilestoneWithProgress): void {
    this.selectedMilestoneId.set(m.id);
    this.milestoneDetailVisible.set(true);
    this.panelService.openLeft(m.name, 'lg');
  }
  closeMilestoneDetail(): void {
    this.milestoneDetailVisible.set(false);
    this.selectedMilestoneId.set(null);
    this.panelService.close('left');
  }
  onMilestoneDetailUpdated(): void {
    this.reloadMilestones();
  }

  openManageMilestones(): void {
    this.newMilestoneName.set('');
    this.editingMilestoneId.set(null);
    this.panelService.openRight('Manage Milestones', 'md');
    this.manageMilestonesVisible.set(true);
  }

  closeManageMilestones(): void {
    this.manageMilestonesVisible.set(false);
    this.panelService.close('right');
  }

  createMilestone(): void {
    const name = this.newMilestoneName().trim();
    if (!name) return;
    this.milestoneService.create(this.projectId(), name)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.newMilestoneName.set('');
        this.reloadMilestones();
      });
  }

  startEditMilestone(milestone: Milestone): void {
    this.editingMilestoneId.set(milestone.id);
    this.editingMilestoneName.set(milestone.name);
  }

  saveEditMilestone(): void {
    const id = this.editingMilestoneId();
    if (!id) return;
    this.milestoneService.update(id, { name: this.editingMilestoneName() })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.editingMilestoneId.set(null);
        this.reloadMilestones();
      });
  }

  cancelEditMilestone(): void {
    this.editingMilestoneId.set(null);
  }

  deleteMilestone(id: string): void {
    this.milestoneService.delete(id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.reloadMilestones());
  }

  private reloadMilestones(): void {
    this.milestoneService.listForProject(this.projectId())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(ms => this.milestones.set(ms));
  }

  visibleLabels(task: Task): Label[] {
    return (task.labels ?? []).slice(0, 3);
  }

  extraLabelCount(task: Task): number {
    const len = task.labels?.length ?? 0;
    return len > 3 ? len - 3 : 0;
  }

  onRowClick(event: MouseEvent, task: Task): void {
    const target = event.target as HTMLElement;
    if (target.closest('p-select, p-button, a, button, .subtask-badge, p-tag, p-popover, .quick-edit-icon')) return;
    const prefix = this.project()?.prefix;
    const taskSlug = prefix ? `${prefix}-${task.task_number}` : String(task.task_number);
    this.router.navigate(['/projects', this.projectSlug(), 'tasks', taskSlug]);
  }

  toggleSubtasks(event: MouseEvent, task: Task): void {
    event.stopPropagation();
    const current = this.expandedSubtasks();
    if (task.id in current) {
      const next = { ...current };
      delete next[task.id];
      this.expandedSubtasks.set(next);
      return;
    }
    // Mark as loading and fetch
    this.loadingSubtasks.update(s => new Set([...s, task.id]));
    this.taskService.list({ project_id: this.projectId(), parent_id: task.id })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(resp => {
        this.expandedSubtasks.update(m => ({ ...m, [task.id]: resp.data }));
        this.loadingSubtasks.update(s => {
          const next = new Set(s);
          next.delete(task.id);
          return next;
        });
      });
  }

  isSubtaskExpanded(taskId: string): boolean {
    return taskId in this.expandedSubtasks();
  }
}
