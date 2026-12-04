CREATE TABLE school_owner (
  singleton INTEGER PRIMARY KEY CHECK (singleton=1),
  user_id INTEGER NOT NULL REFERENCES user(id)
);
INSERT INTO school_owner SELECT 1,id FROM user WHERE role='ADMIN' ORDER BY id LIMIT 1;
CREATE TABLE school_active_role (
  user_id INTEGER PRIMARY KEY REFERENCES user(id),
  role TEXT NOT NULL CHECK (role IN ('admin','teacher','student'))
);
ALTER TABLE school_enrollment ADD COLUMN entered_by INTEGER REFERENCES user(id);
ALTER TABLE school_enrollment ADD COLUMN requested_minutes INTEGER;

CREATE TABLE school_deleted_account (
 user_id INTEGER PRIMARY KEY REFERENCES user(id),
 username TEXT NOT NULL,
 volunteer_number TEXT
);

ALTER TABLE school_task ADD COLUMN publisher_role TEXT NOT NULL DEFAULT 'teacher' CHECK (publisher_role IN ('admin','teacher'));
UPDATE school_task SET publisher_role='admin' WHERE teacher_id IN (SELECT id FROM user WHERE role='ADMIN');
