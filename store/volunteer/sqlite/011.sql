ALTER TABLE school_task ADD COLUMN allow_repeat INTEGER NOT NULL DEFAULT 0 CHECK (allow_repeat IN (0,1));
ALTER TABLE school_task ADD COLUMN participation_start TEXT NOT NULL DEFAULT '';
ALTER TABLE school_task ADD COLUMN participation_end TEXT NOT NULL DEFAULT '';

PRAGMA defer_foreign_keys=ON;
CREATE TABLE school_enrollment_v11 (
  id INTEGER PRIMARY KEY,
  task_id INTEGER NOT NULL REFERENCES school_task(id),
  student_id INTEGER NOT NULL REFERENCES user(id),
  status TEXT NOT NULL DEFAULT 'claimed' CHECK (status IN ('claimed','submitted','returned','approved')),
  description TEXT NOT NULL DEFAULT '',
  review_reason TEXT NOT NULL DEFAULT '',
  reviewed_by INTEGER REFERENCES user(id),
  reviewed_at TEXT,
  review_revision INTEGER NOT NULL DEFAULT 0,
  signature BLOB,
  signature_required INTEGER NOT NULL DEFAULT 0 CHECK (signature_required IN (0,1)),
  check_in TEXT,
  check_out TEXT,
  entered_by INTEGER REFERENCES user(id),
  requested_minutes INTEGER,
  repeat_entry INTEGER NOT NULL DEFAULT 0 CHECK (repeat_entry IN (0,1))
);
INSERT INTO school_enrollment_v11 SELECT *,0 FROM school_enrollment;
DROP TABLE school_enrollment;
ALTER TABLE school_enrollment_v11 RENAME TO school_enrollment;
CREATE INDEX school_enrollment_student ON school_enrollment(student_id);
CREATE INDEX school_enrollment_task_student ON school_enrollment(task_id,student_id);
CREATE UNIQUE INDEX school_single_enrollment ON school_enrollment(task_id,student_id) WHERE repeat_entry=0;
