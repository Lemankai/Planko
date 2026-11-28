ALTER TABLE projects DROP CONSTRAINT IF EXISTS projects_name_min_length;
ALTER TABLE projects DROP CONSTRAINT IF EXISTS projects_prefix_check;
ALTER TABLE projects DROP CONSTRAINT IF EXISTS projects_prefix_unique;
ALTER TABLE projects DROP COLUMN IF EXISTS prefix;
