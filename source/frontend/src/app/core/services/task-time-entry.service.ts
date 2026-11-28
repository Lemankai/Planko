import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { environment } from '../../../environments/environment';
import { TaskTimeEntry, TaskTimeSummary } from '../models/task-time-entry.model';

@Injectable({ providedIn: 'root' })
export class TaskTimeEntryService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiUrl;

  getSummary(taskId: string): Observable<TaskTimeSummary> {
    return this.http.get<TaskTimeSummary>(`${this.baseUrl}/tasks/${taskId}/time-entries`);
  }

  add(taskId: string, body: { duration_minutes: number; note?: string }): Observable<TaskTimeEntry> {
    return this.http.post<TaskTimeEntry>(`${this.baseUrl}/tasks/${taskId}/time-entries`, body);
  }

  update(id: string, body: { duration_minutes?: number; note?: string }): Observable<TaskTimeEntry> {
    return this.http.patch<TaskTimeEntry>(`${this.baseUrl}/time-entries/${id}`, body);
  }

  delete(id: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/time-entries/${id}`);
  }
}
