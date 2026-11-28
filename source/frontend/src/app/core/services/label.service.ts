import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import { Label } from '../models/label.model';
import { ListResponse } from '../models/task.model';

@Injectable({ providedIn: 'root' })
export class LabelService {
  private readonly http = inject(HttpClient);

  listForProject(projectId: string): Observable<Label[]> {
    return this.http
      .get<ListResponse<Label>>(`${environment.apiUrl}/projects/${projectId}/labels`)
      .pipe(map(resp => resp.data));
  }

  create(projectId: string, name: string, color: string): Observable<Label> {
    return this.http.post<Label>(
      `${environment.apiUrl}/projects/${projectId}/labels`,
      { name, color }
    );
  }

  update(id: string, name: string, color: string): Observable<Label> {
    return this.http.patch<Label>(
      `${environment.apiUrl}/labels/${id}`,
      { name, color }
    );
  }

  delete(id: string): Observable<void> {
    return this.http.delete<void>(`${environment.apiUrl}/labels/${id}`);
  }

  setTaskLabels(taskId: string, labelIds: string[]): Observable<void> {
    return this.http.put<void>(
      `${environment.apiUrl}/tasks/${taskId}/labels`,
      { label_ids: labelIds }
    );
  }

  getById(id: string): Observable<Label> {
    return this.http.get<Label>(`${environment.apiUrl}/labels/${id}`);
  }
}
