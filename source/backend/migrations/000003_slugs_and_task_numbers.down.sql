-- Drop trigger and functions
DROP TRIGGER IF EXISTS trg_assign_task_number ON tasks;
DROP FUNCTION IF EXISTS assign_task_number();
DROP FUNCTION IF EXISTS next_task_number(UUID);

-- Remove task_number column
ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_project_task_number_unique;
ALTER TABLE tasks DROP COLUMN IF EXISTS task_number;

-- Remove slug column
ALTER TABLE projects DROP CONSTRAINT IF EXISTS projects_slug_unique;
ALTER TABLE projects DROP COLUMN IF EXISTS slug;
