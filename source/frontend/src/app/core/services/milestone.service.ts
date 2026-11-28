import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import {
  Milestone,
  MilestoneWithProgress,
  MilestoneDetail,
  CriterionItem,
} from '../models/milestone.model';
import { ListResponse } from '../models/task.model';

export interface MilestoneUpdatePayload {
  name?: string;
  description?: string;
  status?: string;
  due_date?: string | null;
  sort_order?: number;
  criteria?: CriterionItem[];
}

@Injectable({ providedIn: 'root' })
export class MilestoneService {
  private readonly http = inject(HttpClient);

  listForProject(projectId: string): Observable<MilestoneWithProgress[]> {
    return this.http
      .get<ListResponse<MilestoneWithProgress>>(
        `${environment.apiUrl}/projects/${projectId}/milestones`
      )
      .pipe(map(resp => resp.data));
  }

  create(
    projectId: string,
    name: string,
    description?: string,
    dueDate?: string
  ): Observable<MilestoneWithProgress> {
    const body: Record<string, string> = { name };
    if (description) body['description'] = description;
    if (dueDate) body['due_date'] = dueDate;
    return this.http.post<MilestoneWithProgress>(
      `${environment.apiUrl}/projects/${projectId}/milestones`,
      body
    );
  }

  update(id: string, data: MilestoneUpdatePayload): Observable<MilestoneWithProgress> {
    return this.http.patch<MilestoneWithProgress>(
      `${environment.apiUrl}/milestones/${id}`,
      data
    );
  }

  delete(id: string): Observable<void> {
    return this.http.delete<void>(`${environment.apiUrl}/milestones/${id}`);
  }

  getById(id: string): Observable<Milestone> {
    // Note: backend GET /milestones/:id now returns MilestoneDetail; this getById is kept
    // for any legacy callers that only need basic milestone fields. Most consumers
    // should call getDetail() instead.
    return this.http.get<Milestone>(`${environment.apiUrl}/milestones/${id}`);
  }

  getDetail(id: string): Observable<MilestoneDetail> {
    return this.http.get<MilestoneDetail>(`${environment.apiUrl}/milestones/${id}`);
  }

  setCustomFields(
    id: string,
    items: Array<{ field_id: string; value: string }>
  ): Observable<void> {
    return this.http.put<void>(
      `${environment.apiUrl}/milestones/${id}/custom-fields`,
      items
    );
  }
}
