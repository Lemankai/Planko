export type FieldType = 'text' | 'markdown' | 'number' | 'range' | 'select' | 'multi_select' | 'diff';
export type EntityType = 'task' | 'milestone';

export interface CustomFieldDefinition {
  id: string;
  project_id: string;
  name: string;
  field_type: FieldType;
  entity_type: EntityType;
  options: string[] | null;
  sort_order: number;
  copy_checked_by_default: boolean;
  created_at: string;
  updated_at: string;
}

export interface DiffMeta {
  version_count: number;
  current_version: number;
  files_changed: number;
  additions: number;
  deletions: number;
}

export interface DiffVersionMeta {
  id: string;
  version_number: number;
  created_by: 'user' | 'api';
  created_at: string;
}

export interface DiffVersion extends DiffVersionMeta {
  content: string;
}

export interface CustomFieldValue {
  id: string;
  task_id: string;
  field_id: string;
  field_name: string;
  field_type: FieldType;
  value: string;
  created_at: string;
  updated_at: string;
  diff_meta?: DiffMeta;
}
