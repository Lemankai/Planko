export type TimeEntrySource = 'manual' | 'auto_dev' | 'auto_cr' | 'auto_merge';

export interface TaskTimeEntry {
  id: string;
  task_id: string;
  duration_minutes: number;
  note: string;
  source: TimeEntrySource;
  created_by: 'user' | 'api';
  token_id?: string | null;
  token_name?: string | null;
  started_at?: string | null;
  ended_at?: string | null;
  created_at: string;
}

export interface TaskTimeSummary {
  total_minutes: number;
  entries: TaskTimeEntry[];
}
