import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import { Project, ProjectWithTaskCount } from '../models/project.model';
import { ListResponse } from '../models/task.model';

@Injectable({ providedIn: 'root' })
export class ProjectService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = `${environment.apiUrl}/projects`;

  list(): Observable<ProjectWithTaskCount[]> {
    return this.http.get<ListResponse<ProjectWithTaskCount>>(this.baseUrl).pipe(
      map(resp => resp.data)
    );
  }

  getById(id: string): Observable<Project> {
    return this.http.get<Project>(`${this.baseUrl}/${id}`);
  }

  create(name: string, prefix: string, description: string): Observable<Project> {
    return this.http.post<Project>(this.baseUrl, { name, prefix, description });
  }

  update(id: string, data: { name?: string; description?: string; cr_round_limit?: number }): Observable<Project> {
    return this.http.patch<Project>(`${this.baseUrl}/${id}`, data);
  }

  archive(id: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${id}`);
  }
}
