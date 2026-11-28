import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import {
  Task,
  TaskDetail,
  TaskHistory,
  CreateTaskRequest,
  UpdateTaskRequest,
  TaskListParams,
  ListResponse,
} from '../models/task.model';

@Injectable({ providedIn: 'root' })
export class TaskService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiUrl}/tasks`;

  list(params: TaskListParams): Observable<ListResponse<Task>> {
    const httpParams: Record<string, string> = { project_id: params.project_id };
    if (params.status) httpParams['status'] = params.status;
    if (params.priority) httpParams['priority'] = params.priority;
    if (params.milestone_id) httpParams['milestone_id'] = params.milestone_id;
    if (params.parent_id) httpParams['parent_id'] = params.parent_id;
    if (params.search) httpParams['search'] = params.search;
    if (params.limit != null) httpParams['limit'] = String(params.limit);
    if (params.offset != null) httpParams['offset'] = String(params.offset);
    if (params.label_ids && params.label_ids.length > 0) {
      httpParams['label_ids'] = params.label_ids.join(',');
    }
    return this.http.get<ListResponse<Task>>(this.baseUrl, { params: httpParams });
  }

  getById(id: string): Observable<TaskDetail> {
    return this.http.get<TaskDetail>(`${this.baseUrl}/${id}`);
  }

  getByProjectAndNumber(projectSlug: string, taskNumber: number): Observable<TaskDetail> {
    return this.http.get<TaskDetail>(`${environment.apiUrl}/projects/${projectSlug}/tasks/${taskNumber}`);
  }

  create(req: CreateTaskRequest): Observable<Task> {
    return this.http.post<Task>(this.baseUrl, req);
  }

  update(id: string, req: UpdateTaskRequest): Observable<Task> {
    return this.http.patch<Task>(`${this.baseUrl}/${id}`, req);
  }

  delete(id: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${id}`);
  }

  getHistory(id: string): Observable<TaskHistory[]> {
    return this.http.get<ListResponse<TaskHistory>>(`${this.baseUrl}/${id}/history`).pipe(
      map(resp => resp.data)
    );
  }

  bulkCreate(tasks: CreateTaskRequest[]): Observable<unknown> {
    return this.http.post<unknown>(`${environment.apiUrl}/tasks/bulk`, { tasks });
  }

  bulkUpdate(tasks: Array<{ id: string } & UpdateTaskRequest>): Observable<unknown> {
    return this.http.patch<unknown>(`${environment.apiUrl}/tasks/bulk`, { tasks });
  }

  addDependency(taskId: string, dependsOnId: string): Observable<void> {
    return this.http.post<void>(`${this.baseUrl}/${taskId}/dependencies`, {
      depends_on_id: dependsOnId
    });
  }

  removeDependency(taskId: string, dependsOnId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${taskId}/dependencies/${dependsOnId}`);
  }

  searchInProject(projectId: string, query: string): Observable<Task[]> {
    return this.list({ project_id: projectId, search: query, limit: 10 }).pipe(
      map(resp => resp.data)
    );
  }
}
