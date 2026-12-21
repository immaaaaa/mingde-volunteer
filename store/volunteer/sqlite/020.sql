DROP INDEX school_hours_export_active_record;
CREATE INDEX school_hours_export_active_record ON school_hours_export_item(enrollment_id) WHERE active = 1;
