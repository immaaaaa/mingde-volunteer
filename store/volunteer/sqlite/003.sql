ALTER TABLE school_task ADD COLUMN reviewer_student_id INTEGER REFERENCES user(id);
CREATE INDEX school_task_reviewer_student ON school_task(reviewer_student_id) WHERE reviewer_student_id IS NOT NULL;
