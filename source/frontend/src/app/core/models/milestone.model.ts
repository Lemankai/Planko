export type MilestoneStatus = 'planning' | 'active' | 'on_hold' | 'closed' | 'cancelled';

export interface CriterionItem {
  id: string;       // UUID v4 generated client-side on add
  text: string;
  checked: boolean;
}

export interface Milestone {
  id: string;
  project_id: string;
  name: string;
  description: string;
  status: MilestoneStatus;
  due_date: string | null;
  sort_order: number;
  criteria: CriterionItem[];
  created_at: string;
  updated_at: string;
}

export interface MilestoneWithProgress extends Milestone {
  task_count: number;
  completed_task_count: number;
}

export interface MilestoneCFValue {
  id: string;
  milestone_id: string;
  field_id: string;
  field_name: string;
  field_type: string;
  value: string;
  created_at: string;
  updated_at: string;
}

export interface MilestoneDetail extends MilestoneWithProgress {
  custom_fields: MilestoneCFValue[];
}
