ALTER TABLE school_task ADD COLUMN location_lat REAL;
ALTER TABLE school_task ADD COLUMN location_lng REAL;
ALTER TABLE school_task ADD COLUMN deleted_at TEXT;

CREATE TABLE school_task_attachment (
  id TEXT PRIMARY KEY,
  task_id INTEGER NOT NULL REFERENCES school_task(id),
  name TEXT NOT NULL,
  mime TEXT NOT NULL,
  size INTEGER NOT NULL CHECK (size > 0)
);
CREATE INDEX school_task_attachment_task ON school_task_attachment(task_id);
