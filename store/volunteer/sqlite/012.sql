CREATE TABLE school_todo_read (
  user_id INTEGER NOT NULL REFERENCES user(id),
  todo_key TEXT NOT NULL,
  version TEXT NOT NULL,
  PRIMARY KEY(user_id,todo_key)
);

CREATE INDEX school_enrollment_pending ON school_enrollment(task_id) WHERE status='submitted';
CREATE INDEX school_enrollment_unsigned ON school_enrollment(student_id) WHERE status='approved' AND signature_required=1 AND signature IS NULL;
CREATE INDEX school_enrollment_returned ON school_enrollment(student_id) WHERE status='returned';
