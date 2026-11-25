ALTER TABLE school_enrollment ADD COLUMN review_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE school_hours_export ADD COLUMN invalidated_at TEXT NOT NULL DEFAULT '';

-- Export history refers to the enrollment even after an approval is withdrawn.
CREATE TABLE school_hours_export_item_v7 (
  export_id INTEGER NOT NULL REFERENCES school_hours_export(id),
  enrollment_id INTEGER NOT NULL REFERENCES school_enrollment(id),
  active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
  PRIMARY KEY (export_id, enrollment_id)
);
INSERT INTO school_hours_export_item_v7 SELECT export_id,enrollment_id,active FROM school_hours_export_item;
DROP TABLE school_hours_export_item;
ALTER TABLE school_hours_export_item_v7 RENAME TO school_hours_export_item;
CREATE UNIQUE INDEX school_hours_export_active_record ON school_hours_export_item(enrollment_id) WHERE active = 1;

CREATE TABLE school_review_revocation (
  enrollment_id INTEGER NOT NULL REFERENCES school_enrollment(id),
  review_revision INTEGER NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('approved','returned')),
  minutes INTEGER NOT NULL,
  review_reason TEXT NOT NULL,
  reviewed_by INTEGER REFERENCES user(id),
  reviewed_at TEXT,
  revoked_by INTEGER NOT NULL REFERENCES user(id),
  revoked_at TEXT NOT NULL,
  PRIMARY KEY (enrollment_id, review_revision)
);
