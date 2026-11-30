ALTER TABLE school_task ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0,1));
ALTER TABLE school_profile ADD COLUMN phone TEXT;
ALTER TABLE school_registration ADD COLUMN phone TEXT;
ALTER TABLE school_enrollment ADD COLUMN signature BLOB;
ALTER TABLE school_enrollment ADD COLUMN signature_required INTEGER NOT NULL DEFAULT 0 CHECK (signature_required IN (0,1));
ALTER TABLE school_enrollment ADD COLUMN check_in TEXT;
ALTER TABLE school_enrollment ADD COLUMN check_out TEXT;
CREATE TABLE school_credit_adjustment (
  id INTEGER PRIMARY KEY,
  enrollment_id INTEGER NOT NULL REFERENCES school_enrollment(id),
  old_minutes INTEGER NOT NULL,
  new_minutes INTEGER NOT NULL,
  reason TEXT NOT NULL,
  changed_by INTEGER NOT NULL REFERENCES user(id),
  changed_at TEXT NOT NULL
);
