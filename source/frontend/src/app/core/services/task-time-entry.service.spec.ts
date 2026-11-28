import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { TaskTimeEntryService } from './task-time-entry.service';
import { TaskTimeEntry, TaskTimeSummary } from '../models/task-time-entry.model';
import { environment } from '../../../environments/environment';

describe('TaskTimeEntryService', () => {
  let service: TaskTimeEntryService;
  let httpMock: HttpTestingController;
  const base = environment.apiUrl;
  const taskId = 'task-uuid-123';
  const entryId = 'entry-uuid-456';

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        TaskTimeEntryService,
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    service = TestBed.inject(TaskTimeEntryService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('getSummary() sends GET to /tasks/{id}/time-entries', () => {
    const mockSummary: TaskTimeSummary = { total_minutes: 45, entries: [] };

    service.getSummary(taskId).subscribe(result => {
      expect(result.total_minutes).toBe(45);
    });

    const req = httpMock.expectOne(`${base}/tasks/${taskId}/time-entries`);
    expect(req.request.method).toBe('GET');
    req.flush(mockSummary);
  });

  it('add() sends POST to /tasks/{id}/time-entries with body', () => {
    const mockEntry: TaskTimeEntry = {
      id: entryId,
      task_id: taskId,
      duration_minutes: 30,
      note: 'test',
      source: 'manual',
      created_by: 'api',
      created_at: new Date().toISOString(),
    };

    service.add(taskId, { duration_minutes: 30, note: 'test' }).subscribe(result => {
      expect(result.id).toBe(entryId);
    });

    const req = httpMock.expectOne(`${base}/tasks/${taskId}/time-entries`);
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ duration_minutes: 30, note: 'test' });
    req.flush(mockEntry);
  });

  it('update() sends PATCH to /time-entries/{id}', () => {
    const mockEntry: TaskTimeEntry = {
      id: entryId,
      task_id: taskId,
      duration_minutes: 60,
      note: 'updated',
      source: 'manual',
      created_by: 'user',
      created_at: new Date().toISOString(),
    };

    service.update(entryId, { duration_minutes: 60 }).subscribe(result => {
      expect(result.duration_minutes).toBe(60);
    });

    const req = httpMock.expectOne(`${base}/time-entries/${entryId}`);
    expect(req.request.method).toBe('PATCH');
    req.flush(mockEntry);
  });

  it('delete() sends DELETE to /time-entries/{id}', () => {
    service.delete(entryId).subscribe();

    const req = httpMock.expectOne(`${base}/time-entries/${entryId}`);
    expect(req.request.method).toBe('DELETE');
    req.flush(null);
  });
});
