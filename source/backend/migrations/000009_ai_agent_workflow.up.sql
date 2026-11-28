-- Extend task status set and change default
ALTER TABLE tasks DROP CONSTRAINT tasks_status_check;
ALTER TABLE tasks ADD CONSTRAINT tasks_status_check
  CHECK (status IN ('backlog', 'todo', 'in_progress', 'in_review', 'changes_requested', 'approved', 'done', 'cancelled'));
ALTER TABLE tasks ALTER COLUMN status SET DEFAULT 'backlog';

-- CR round tracking
ALTER TABLE tasks ADD COLUMN cr_round INTEGER NOT NULL DEFAULT 0;
ALTER TABLE projects ADD COLUMN cr_round_limit INTEGER NOT NULL DEFAULT 5;
