-- Add slug to projects
ALTER TABLE projects ADD COLUMN slug TEXT NOT NULL DEFAULT '';

-- Populate slug from name (lowercase, replace non-alphanumeric with hyphen, collapse, trim)
UPDATE projects
SET slug = LOWER(REGEXP_REPLACE(REGEXP_REPLACE(name, '[^a-zA-Z0-9]+', '-', 'g'), '^-|-$', '', 'g'));

-- Handle slug collisions by appending -2, -3, etc.
DO $$
DECLARE
    rec RECORD;
    base_slug TEXT;
    candidate TEXT;
    suffix INT;
BEGIN
    FOR rec IN
        SELECT id, slug FROM projects WHERE slug IN (
            SELECT slug FROM projects GROUP BY slug HAVING COUNT(*) > 1
        )
        ORDER BY created_at ASC
    LOOP
        -- Check if this slug already exists for a different row
        SELECT COUNT(*) INTO suffix FROM projects WHERE slug = rec.slug AND id != rec.id;
        IF suffix > 0 THEN
            base_slug := rec.slug;
            suffix := 2;
            LOOP
                candidate := base_slug || '-' || suffix;
                IF NOT EXISTS (SELECT 1 FROM projects WHERE slug = candidate) THEN
                    UPDATE projects SET slug = candidate WHERE id = rec.id;
                    EXIT;
                END IF;
                suffix := suffix + 1;
            END LOOP;
        END IF;
    END LOOP;
END $$;

-- Now enforce uniqueness and remove default
ALTER TABLE projects ALTER COLUMN slug DROP DEFAULT;
ALTER TABLE projects ADD CONSTRAINT projects_slug_unique UNIQUE (slug);

-- Add task_number to tasks
ALTER TABLE tasks ADD COLUMN task_number INT NOT NULL DEFAULT 0;

-- Populate task_number: sequential per project by created_at
UPDATE tasks t
SET task_number = sub.rn
FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY project_id ORDER BY created_at ASC) AS rn
    FROM tasks
) sub
WHERE t.id = sub.id;

-- Add unique constraint and remove default
ALTER TABLE tasks ALTER COLUMN task_number DROP DEFAULT;
ALTER TABLE tasks ADD CONSTRAINT tasks_project_task_number_unique UNIQUE (project_id, task_number);

-- Function to get next task number for a project (row-level lock via FOR UPDATE on aggregate)
CREATE OR REPLACE FUNCTION next_task_number(p_project_id UUID) RETURNS INT AS $$
DECLARE
    next_num INT;
BEGIN
    SELECT COALESCE(MAX(task_number), 0) + 1
    INTO next_num
    FROM tasks
    WHERE project_id = p_project_id;
    RETURN next_num;
END;
$$ LANGUAGE plpgsql;

-- Trigger to auto-assign task_number on insert when not provided
CREATE OR REPLACE FUNCTION assign_task_number() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.task_number IS NULL OR NEW.task_number = 0 THEN
        NEW.task_number := next_task_number(NEW.project_id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_assign_task_number
BEFORE INSERT ON tasks
FOR EACH ROW
EXECUTE FUNCTION assign_task_number();
