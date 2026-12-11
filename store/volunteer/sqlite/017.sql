CREATE TABLE school_notice (
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES user(id),
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  detail TEXT NOT NULL,
  task_id INTEGER REFERENCES school_task(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL,
  read_at TEXT
);
CREATE INDEX school_notice_user ON school_notice(user_id,read_at);
