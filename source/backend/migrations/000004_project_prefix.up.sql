-- Add prefix column (2-3 uppercase letters, unique, required)
ALTER TABLE projects ADD COLUMN prefix TEXT NOT NULL DEFAULT '';

-- Populate existing projects with auto-generated prefixes from name
-- Take first 2-3 uppercase consonants or letters from the name
DO $$
DECLARE
    rec RECORD;
    candidate TEXT;
    base TEXT;
    suffix INT;
BEGIN
    FOR rec IN SELECT id, name FROM projects ORDER BY created_at ASC LOOP
        -- Take first 2 uppercase letters from name
        base := UPPER(LEFT(REGEXP_REPLACE(rec.name, '[^a-zA-Z]', '', 'g'), 2));
        IF LENGTH(base) < 2 THEN
            base := 'PR';
        END IF;
        candidate := base;
        -- If collision, try 3 letters
        IF EXISTS (SELECT 1 FROM projects WHERE prefix = candidate AND id != rec.id) THEN
            candidate := UPPER(LEFT(REGEXP_REPLACE(rec.name, '[^a-zA-Z]', '', 'g'), 3));
            IF LENGTH(candidate) < 2 THEN
                candidate := 'PR' || suffix;
            END IF;
        END IF;
        -- If still collision, append number suffix to 2-char base
        suffix := 2;
        WHILE EXISTS (SELECT 1 FROM projects WHERE prefix = candidate AND id != rec.id) LOOP
            candidate := base || suffix;
            candidate := LEFT(candidate, 3); -- max 3 chars
            suffix := suffix + 1;
            IF suffix > 9 THEN EXIT; END IF;
        END LOOP;
        UPDATE projects SET prefix = candidate WHERE id = rec.id;
    END LOOP;
END $$;

-- Remove default and add constraints
ALTER TABLE projects ALTER COLUMN prefix DROP DEFAULT;
ALTER TABLE projects ADD CONSTRAINT projects_prefix_unique UNIQUE (prefix);
ALTER TABLE projects ADD CONSTRAINT projects_prefix_check CHECK (prefix ~ '^[A-Z]{2,3}$');
ALTER TABLE projects ADD CONSTRAINT projects_name_min_length CHECK (LENGTH(name) >= 4);
