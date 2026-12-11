ALTER TABLE school_invitation_submission ADD COLUMN position_id INTEGER REFERENCES school_task_position(id);

CREATE INDEX school_invitation_submission_position ON school_invitation_submission(position_id,state);
