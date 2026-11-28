import { inject, Injectable } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { environment } from '../../../environments/environment';
import {
  CustomFieldDefinition,
  DiffVersion,
  DiffVersionMeta,
  EntityType,
} from '../models/custom-field.model';

@Injectable({ providedIn: 'root' })
export class CustomFieldService {
  private readonly http = inject(HttpClient);

  listForProject(projectId: string, entityType?: EntityType): Observable<CustomFieldDefinition[]> {
    // Backend returns bare array, NOT {data: [...]} envelope
    let params = new HttpParams();
    if (entityType) {
      params = params.set('entity_type', entityType);
    }
    return this.http.get<CustomFieldDefinition[]>(
      `${environment.apiUrl}/projects/${projectId}/custom-fields`,
      { params }
    );
  }

  create(
    projectId: string,
    name: string,
    fieldType: string,
    options: string[] | null,
    sortOrder: number,
    entityType: EntityType = 'task',
    copyCheckedByDefault?: boolean,
  ): Observable<CustomFieldDefinition> {
    const body: Record<string, unknown> = {
      name, field_type: fieldType, options, sort_order: sortOrder, entity_type: entityType,
    };
    if (copyCheckedByDefault !== undefined) {
      body['copy_checked_by_default'] = copyCheckedByDefault;
    }
    return this.http.post<CustomFieldDefinition>(
      `${environment.apiUrl}/projects/${projectId}/custom-fields`,
      body
    );
  }

  update(
    id: string,
    body: { name?: string; sort_order?: number; options?: string[] | null; copy_checked_by_default?: boolean }
  ): Observable<CustomFieldDefinition> {
    return this.http.patch<CustomFieldDefinition>(
      `${environment.apiUrl}/custom-fields/${id}`,
      body
    );
  }

  delete(id: string): Observable<void> {
    return this.http.delete<void>(`${environment.apiUrl}/custom-fields/${id}`);
  }

  setValues(taskId: string, items: Array<{ field_id: string; value: string }>): Observable<void> {
    return this.http.put<void>(
      `${environment.apiUrl}/tasks/${taskId}/custom-fields`,
      items
    );
  }

  copyFromProject(targetProjectId: string, sourceProjectId: string): Observable<CustomFieldDefinition[]> {
    return this.http.post<CustomFieldDefinition[]>(
      `${environment.apiUrl}/projects/${targetProjectId}/custom-fields/copy-from`,
      { source_project_id: sourceProjectId }
    );
  }

  listDiffVersions(taskId: string, fieldId: string): Observable<DiffVersionMeta[]> {
    return this.http.get<DiffVersionMeta[]>(
      `${environment.apiUrl}/tasks/${taskId}/custom-fields/${fieldId}/diff-versions`
    );
  }

  getDiffVersion(taskId: string, fieldId: string, versionId: string): Observable<DiffVersion> {
    return this.http.get<DiffVersion>(
      `${environment.apiUrl}/tasks/${taskId}/custom-fields/${fieldId}/diff-versions/${versionId}`
    );
  }

  restoreDiffVersion(taskId: string, fieldId: string, versionId: string): Observable<DiffVersion> {
    return this.http.post<DiffVersion>(
      `${environment.apiUrl}/tasks/${taskId}/custom-fields/${fieldId}/diff-versions/restore`,
      { version_id: versionId }
    );
  }

  listVersions(taskId: string, fieldId: string): Observable<DiffVersionMeta[]> {
    return this.http.get<DiffVersionMeta[]>(
      `${environment.apiUrl}/tasks/${taskId}/custom-fields/${fieldId}/versions`
    );
  }

  restoreVersion(taskId: string, fieldId: string, versionId: string): Observable<DiffVersion> {
    return this.http.post<DiffVersion>(
      `${environment.apiUrl}/tasks/${taskId}/custom-fields/${fieldId}/versions/restore`,
      { version_id: versionId }
    );
  }
}
