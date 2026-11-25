CREATE TABLE school_profile (
  user_id INTEGER PRIMARY KEY REFERENCES user(id),
  role TEXT NOT NULL CHECK (role IN ('teacher','student')),
  class_name TEXT NOT NULL DEFAULT ''
);

CREATE TABLE school_registration (
  id INTEGER PRIMARY KEY,
  username TEXT NOT NULL COLLATE NOCASE,
  name TEXT NOT NULL,
  class_name TEXT NOT NULL,
  password_hash TEXT,
  state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','approved','rejected')),
  reviewed_by INTEGER REFERENCES user(id),
  reviewed_at TEXT
);
CREATE UNIQUE INDEX school_pending_username ON school_registration(username) WHERE state = 'pending';

CREATE TABLE school_task (
  id INTEGER PRIMARY KEY,
  teacher_id INTEGER NOT NULL REFERENCES user(id),
  title TEXT NOT NULL,
  description TEXT NOT NULL,
  location TEXT NOT NULL,
  starts_at TEXT NOT NULL,
  deadline TEXT NOT NULL,
  capacity INTEGER NOT NULL CHECK (capacity > 0),
  estimated_minutes INTEGER NOT NULL CHECK (estimated_minutes > 0)
);

CREATE TABLE school_enrollment (
  id INTEGER PRIMARY KEY,
  task_id INTEGER NOT NULL REFERENCES school_task(id),
  student_id INTEGER NOT NULL REFERENCES user(id),
  status TEXT NOT NULL DEFAULT 'claimed' CHECK (status IN ('claimed','submitted','returned','approved')),
  description TEXT NOT NULL DEFAULT '',
  review_reason TEXT NOT NULL DEFAULT '',
  reviewed_by INTEGER REFERENCES user(id),
  reviewed_at TEXT,
  UNIQUE(task_id, student_id)
);
CREATE INDEX school_enrollment_student ON school_enrollment(student_id);

CREATE TABLE school_credit (
  enrollment_id INTEGER PRIMARY KEY REFERENCES school_enrollment(id),
  minutes INTEGER NOT NULL CHECK (minutes > 0)
);

CREATE TABLE school_proof (
  id TEXT PRIMARY KEY,
  enrollment_id INTEGER NOT NULL REFERENCES school_enrollment(id),
  mime TEXT NOT NULL,
  size INTEGER NOT NULL CHECK (size > 0)
);
CREATE INDEX school_proof_enrollment ON school_proof(enrollment_id);

CREATE TABLE school_image (
  kind TEXT NOT NULL CHECK (kind IN ('avatar','icon')),
  owner_id INTEGER NOT NULL CHECK ((kind = 'icon' AND owner_id = 0) OR (kind = 'avatar' AND owner_id > 0)),
  mime TEXT NOT NULL,
  contents BLOB NOT NULL,
  PRIMARY KEY (kind, owner_id)
);
