package sqlite

import (
	"context"

	school "github.com/usememos/memos/store/volunteer"
)

// ActivityDates lists published tasks across the academy and retired tasks with approved credits.
func (s *Store) ActivityDates(ctx context.Context, who school.Actor) ([]school.ActivityDate, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.title,t.starts_at FROM school_task t
		WHERE t.deleted_at IS NULL OR EXISTS(
			SELECT 1 FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id WHERE e.task_id=t.id)
		ORDER BY t.starts_at DESC,t.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dates := make([]school.ActivityDate, 0)
	for rows.Next() {
		var activity school.ActivityDate
		if err := rows.Scan(&activity.ID, &activity.Title, &activity.StartsAt); err != nil {
			return nil, err
		}
		dates = append(dates, activity)
	}
	return dates, rows.Err()
}

// TaskAttendance reads the active task and its roster from one snapshot.
func (s *Store) TaskAttendance(ctx context.Context, who school.Actor, taskID int32) (school.ActivityDate, []school.AttendanceEntry, error) {
	var task school.ActivityDate
	if who.Role != "teacher" && who.Role != "admin" {
		return task, nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.title,t.starts_at,COALESCE(e.id,0),
		COALESCE(p.volunteer_number,''),COALESCE(NULLIF(u.nickname,''),u.username,''),COALESCE(c.minutes,0)
		FROM school_task t LEFT JOIN school_enrollment e ON e.task_id=t.id
		LEFT JOIN user u ON u.id=e.student_id
		LEFT JOIN school_profile p ON p.user_id=e.student_id
		LEFT JOIN school_credit c ON c.enrollment_id=e.id
		WHERE t.id=? AND t.deleted_at IS NULL AND (?='admin' OR t.teacher_id=?)
		ORDER BY e.id`, taskID, who.Role, who.ID)
	if err != nil {
		return task, nil, err
	}
	defer rows.Close()
	var entries []school.AttendanceEntry
	for rows.Next() {
		var enrollmentID int32
		var entry school.AttendanceEntry
		if err := rows.Scan(&task.ID, &task.Title, &task.StartsAt, &enrollmentID, &entry.Number, &entry.Name, &entry.ApprovedMinutes); err != nil {
			return task, nil, err
		}
		if enrollmentID != 0 {
			entries = append(entries, entry)
		}
	}
	if err := rows.Err(); err != nil {
		return task, nil, err
	}
	if task.ID == 0 {
		return task, nil, school.ErrForbidden
	}
	return task, entries, nil
}
