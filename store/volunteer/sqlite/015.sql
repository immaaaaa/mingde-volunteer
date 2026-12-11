CREATE TABLE school_task_position (
  id INTEGER PRIMARY KEY,
  task_id INTEGER NOT NULL REFERENCES school_task(id),
  name TEXT NOT NULL,
  starts_at TEXT NOT NULL,
  ends_at TEXT NOT NULL,
  minutes INTEGER NOT NULL,
  capacity INTEGER NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX school_task_position_name ON school_task_position(task_id, name);
CREATE INDEX school_task_position_task ON school_task_position(task_id, sort_order);

ALTER TABLE school_enrollment ADD COLUMN position_id INTEGER REFERENCES school_task_position(id);
ALTER TABLE school_task ADD COLUMN positions_enabled INTEGER NOT NULL DEFAULT 0;
