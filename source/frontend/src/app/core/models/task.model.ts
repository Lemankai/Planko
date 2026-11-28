import { Label } from './label.model';
import { CustomFieldValue } from './custom-field.model';
import { TaskTimeSummary } from './task-time-entry.model';

export type TaskStatus =
  | 'backlog'
  | 'todo'
  | 'in_progress'
  | 'in_review'
  | 'changes_requested'
  | 'approved'
  | 'done'
  | 'cancelled';
export type TaskPriority = 'urgent' | 'high' | 'medium' | 'low' | 'none';

export interface DependencyDetail {
  id: string;
  title: string;
  status: TaskStatus;
  task_number: number;
}

export interface ListResponse<T> {
  data: T[];
  pagination: { total: number; limit: number; offset: number };
}

export interface Task {
  id: string;
  project_id: string;
  parent_id: string | null;
  milestone_id: string | null;
  title: string;
  description: string;
  status: TaskStatus;
  priority: TaskPriority;
  sort_order: number;
  cr_round: number;
  task_number: number;
  children_count: number;
  is_blocked: boolean;
  created_at: string;
  updated_at: string;
  labels: Label[];
  total_minutes?: number;
}

export interface BreadcrumbItem {
  id: string;
  title: string;
  task_number: number;
}

export interface TaskHistory {
  id: string;
  task_id: string;
  field_name: string;
  old_value: string | null;
  new_value: string | null;
  changed_by: 'user' | 'api';
  created_at: string;
}

export interface TaskDetail extends Task {
  children: Task[];
  children_count: number;
  breadcrumbs: BreadcrumbItem[];
  history: TaskHistory[];
  custom_fields: CustomFieldValue[];
  dependencies: DependencyDetail[];
  dependents: DependencyDetail[];
  time_summary?: TaskTimeSummary;
}

export interface CreateTaskRequest {
  project_id: string;
  parent_id?: string | null;
  milestone_id?: string | null;
  title: string;
  description?: string;
  status?: TaskStatus;
  priority?: TaskPriority;
}

export interface UpdateTaskRequest {
  title?: string;
  description?: string;
  status?: string;
  priority?: string;
  sort_order?: number;
  milestone_id?: string | null;
  parent_id?: string | null;
}

export interface BulkTaskResult {
  id: string;
  success: boolean;
  error?: string;
}

export interface TaskListParams {
  project_id: string;
  status?: string;
  priority?: string;
  milestone_id?: string;
  parent_id?: string;
  search?: string;
  limit?: number;
  offset?: number;
  label_ids?: string[];
}
