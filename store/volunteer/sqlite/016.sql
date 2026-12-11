ALTER TABLE school_task_position ADD COLUMN deleted_at TEXT;

DROP INDEX IF EXISTS school_task_position_name;

CREATE UNIQUE INDEX school_task_position_name ON school_task_position(task_id, name) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX school_enrollment_position ON school_enrollment(task_id, student_id, position_id) WHERE position_id IS NOT NULL;
