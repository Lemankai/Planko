ALTER TABLE projects DROP COLUMN cr_round_limit;
ALTER TABLE tasks DROP COLUMN cr_round;
ALTER TABLE tasks DROP CONSTRAINT tasks_status_check;
ALTER TABLE tasks ADD CONSTRAINT tasks_status_check
  CHECK (status IN ('todo', 'in_progress', 'in_review', 'done', 'cancelled'));
ALTER TABLE tasks ALTER COLUMN status SET DEFAULT 'todo';
