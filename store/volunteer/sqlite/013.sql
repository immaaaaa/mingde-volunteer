CREATE TABLE school_registration_window (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  expires_at TEXT NOT NULL,
  enabled_by INTEGER REFERENCES user(id) ON DELETE SET NULL
);
