CREATE TABLE school_import_record (
  number TEXT NOT NULL COLLATE NOCASE,
  project TEXT NOT NULL,
  starts_at TEXT NOT NULL,
  ends_at TEXT NOT NULL,
  witness TEXT NOT NULL,
  minutes INTEGER NOT NULL,
  enrollment_id INTEGER UNIQUE REFERENCES school_enrollment(id) ON DELETE SET NULL,
  PRIMARY KEY(number, project, starts_at, ends_at)
);
