import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import { ApiToken, ApiTokenWithSecret, CreateApiTokenRequest } from '../models/api-token';
import { ListResponse } from '../models/task.model';

@Injectable({ providedIn: 'root' })
export class ApiTokenService {
  private readonly http = inject(HttpClient);

  list(): Observable<ApiToken[]> {
    return this.http
      .get<ListResponse<ApiToken>>(`${environment.apiUrl}/api-tokens`)
      .pipe(map(resp => resp.data));
  }

  listForProject(projectId: string): Observable<ApiToken[]> {
    return this.http
      .get<ListResponse<ApiToken>>(`${environment.apiUrl}/projects/${projectId}/api-tokens`)
      .pipe(map(resp => resp.data));
  }

  getById(id: string): Observable<ApiToken> {
    return this.http.get<ApiToken>(`${environment.apiUrl}/api-tokens/${id}`);
  }

  create(req: CreateApiTokenRequest): Observable<ApiTokenWithSecret> {
    return this.http.post<ApiTokenWithSecret>(`${environment.apiUrl}/api-tokens`, req);
  }

  regenerate(id: string): Observable<ApiTokenWithSecret> {
    return this.http.post<ApiTokenWithSecret>(`${environment.apiUrl}/api-tokens/${id}/regenerate`, {});
  }

  delete(id: string): Observable<void> {
    return this.http.delete<void>(`${environment.apiUrl}/api-tokens/${id}`);
  }
}
