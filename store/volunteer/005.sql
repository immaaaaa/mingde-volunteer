ALTER TABLE school_profile ADD COLUMN volunteer_number TEXT COLLATE NOCASE;
ALTER TABLE school_registration ADD COLUMN volunteer_number TEXT COLLATE NOCASE;
CREATE UNIQUE INDEX school_profile_volunteer_number ON school_profile(volunteer_number) WHERE volunteer_number IS NOT NULL;
CREATE UNIQUE INDEX school_pending_volunteer_number ON school_registration(volunteer_number)
  WHERE state = 'pending' AND volunteer_number IS NOT NULL;

CREATE TABLE school_hours_export (
  id INTEGER PRIMARY KEY,
  start_date TEXT NOT NULL,
  end_date TEXT NOT NULL,
  proof_by TEXT NOT NULL,
  entered_by TEXT NOT NULL,
  created_by INTEGER NOT NULL REFERENCES user(id),
  created_at TEXT NOT NULL,
  record_count INTEGER NOT NULL,
  student_count INTEGER NOT NULL,
  hour_tenths INTEGER NOT NULL,
  rows_json TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','archived','restored')),
  changed_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE school_hours_export_item (
  export_id INTEGER NOT NULL REFERENCES school_hours_export(id),
  enrollment_id INTEGER NOT NULL REFERENCES school_credit(enrollment_id),
  active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
  PRIMARY KEY (export_id, enrollment_id)
);
CREATE UNIQUE INDEX school_hours_export_active_record ON school_hours_export_item(enrollment_id) WHERE active = 1;
