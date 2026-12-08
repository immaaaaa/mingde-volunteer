CREATE TABLE school_activity_invitation (
  id INTEGER PRIMARY KEY,
  task_id INTEGER NOT NULL REFERENCES school_task(id),
  token_hash TEXT NOT NULL UNIQUE,
  expires_at TEXT NOT NULL,
  revoked_at TEXT,
  created_by INTEGER REFERENCES user(id) ON DELETE SET NULL
);
CREATE INDEX school_activity_invitation_task ON school_activity_invitation(task_id);

CREATE TABLE school_invitation_submission (
  id INTEGER PRIMARY KEY,
  invitation_id INTEGER NOT NULL REFERENCES school_activity_invitation(id),
  task_id INTEGER NOT NULL REFERENCES school_task(id),
  name TEXT NOT NULL,
  student_number TEXT NOT NULL COLLATE NOCASE,
  volunteer_number TEXT NOT NULL COLLATE NOCASE,
  phone TEXT NOT NULL,
  check_in TEXT NOT NULL,
  check_out TEXT NOT NULL,
  minutes INTEGER NOT NULL CHECK (minutes BETWEEN 1 AND 1440),
  signature BLOB NOT NULL,
  state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','approved','rejected')),
  created_at TEXT NOT NULL,
  reviewed_by INTEGER REFERENCES user(id) ON DELETE SET NULL,
  reviewed_at TEXT,
  enrollment_id INTEGER UNIQUE REFERENCES school_enrollment(id)
);
CREATE INDEX school_invitation_submission_task ON school_invitation_submission(task_id,state);
CREATE INDEX school_invitation_submission_identity ON school_invitation_submission(task_id,student_number,volunteer_number);
