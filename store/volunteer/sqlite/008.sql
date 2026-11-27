CREATE TABLE school_historical_student (
  user_id INTEGER PRIMARY KEY REFERENCES school_profile(user_id),
  student_number TEXT COLLATE NOCASE UNIQUE
);
