export interface Project {
  id: string;
  name: string;
  slug: string;
  prefix: string;
  description: string;
  status: 'active' | 'archived';
  cr_round_limit: number;
  created_at: string;
  updated_at: string;
}

export interface ProjectWithTaskCount extends Project {
  task_count: number;
}
