import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { of } from 'rxjs';
import { MessageService } from 'primeng/api';
import { TaskTimeTrackingComponent } from './task-time-tracking.component';
import { TaskTimeEntryService } from '../../../../core/services/task-time-entry.service';
import { TaskTimeSummary, TaskTimeEntry } from '../../../../core/models/task-time-entry.model';

function makeSummary(overrides: Partial<TaskTimeSummary> = {}): TaskTimeSummary {
  return { total_minutes: 0, entries: [], ...overrides };
}

function makeEntry(overrides: Partial<TaskTimeEntry> = {}): TaskTimeEntry {
  return {
    id: 'entry-1',
    task_id: 'task-1',
    duration_minutes: 30,
    note: '',
    source: 'manual',
    created_by: 'user',
    created_at: new Date().toISOString(),
    ...overrides,
  };
}

describe('TaskTimeTrackingComponent', () => {
  let fixture: ComponentFixture<TaskTimeTrackingComponent>;
  let component: TaskTimeTrackingComponent;
  let svcSpy: jasmine.SpyObj<TaskTimeEntryService>;

  beforeEach(async () => {
    svcSpy = jasmine.createSpyObj<TaskTimeEntryService>('TaskTimeEntryService', ['getSummary', 'add', 'update', 'delete']);
    svcSpy.getSummary.and.returnValue(of(makeSummary()));

    await TestBed.configureTestingModule({
      imports: [TaskTimeTrackingComponent],
      providers: [
        { provide: TaskTimeEntryService, useValue: svcSpy },
        MessageService,
        provideNoopAnimations(),
      ],
    }).compileComponents();
  });

  function create(inputs: { taskId?: string; initialSummary?: TaskTimeSummary | null } = {}): void {
    fixture = TestBed.createComponent(TaskTimeTrackingComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('taskId', inputs.taskId ?? 'task-1');
    if (inputs.initialSummary !== undefined) {
      fixture.componentRef.setInput('initialSummary', inputs.initialSummary);
    }
    fixture.detectChanges();
  }

  it('renders total from initialSummary without fetching from server', () => {
    const summary = makeSummary({ total_minutes: 125, entries: [] });
    create({ initialSummary: summary });

    expect(svcSpy.getSummary).not.toHaveBeenCalled();
    expect(component.total()).toBe(125);
    const el: HTMLElement = fixture.nativeElement;
    expect(el.textContent).toContain('2h 5min');
  });

  it('opens add dialog on button click and clears editingEntry', () => {
    create({ initialSummary: makeSummary({ total_minutes: 0, entries: [] }) });

    // Expand to reveal the Add button
    component.expanded.set(true);
    fixture.detectChanges();

    const addButton: HTMLElement | null = fixture.nativeElement.querySelector('p-button[label="Add time"]');
    expect(addButton).toBeTruthy();

    component.openAddDialog();
    fixture.detectChanges();

    expect(component.dialogVisible).toBeTrue();
    expect(component.editingEntry()).toBeNull();
  });

  it('shows edit/delete actions only for manual entries, not for auto_dev entries', () => {
    const manualEntry = makeEntry({ id: 'e1', source: 'manual', duration_minutes: 30 });
    const autoEntry = makeEntry({ id: 'e2', source: 'auto_dev', duration_minutes: 15 });
    const summary = makeSummary({ total_minutes: 45, entries: [manualEntry, autoEntry] });

    create({ initialSummary: summary });
    component.expanded.set(true);
    fixture.detectChanges();

    const el: HTMLElement = fixture.nativeElement;
    // entry-actions blocks should only appear for the manual entry
    const actionBlocks = el.querySelectorAll('.entry-actions');
    expect(actionBlocks.length).toBe(1);

    // Only the manual entry's row should contain the pencil icon
    const pencilIcons = el.querySelectorAll('p-button[icon="pi pi-pencil"]');
    expect(pencilIcons.length).toBe(1);
  });
});
