ALTER TABLE school_hours_export ADD COLUMN task_id INTEGER REFERENCES school_task(id);
ALTER TABLE school_hours_export ADD COLUMN task_title TEXT NOT NULL DEFAULT '';
ALTER TABLE school_hours_export ADD COLUMN month TEXT NOT NULL DEFAULT '';
