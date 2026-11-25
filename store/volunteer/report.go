package volunteer

import (
	"context"
	"strings"
	"unicode/utf8"
)

// TeacherProfile holds the teacher's optional personal details.
type TeacherProfile struct {
	Faculty, Department, Position string
}

// TeacherProfile returns the authenticated teacher's details.
func (s *Store) TeacherProfile(ctx context.Context, who Actor) (TeacherProfile, error) {
	var p TeacherProfile
	if who.Role != "teacher" {
		return p, ErrForbidden
	}
	err := s.db.QueryRowContext(ctx, "SELECT faculty,department,position FROM school_profile WHERE user_id=? AND role='teacher'", who.ID).
		Scan(&p.Faculty, &p.Department, &p.Position)
	return p, err
}

// UpdateTeacherProfile updates only the authenticated teacher's details.
func (s *Store) UpdateTeacherProfile(ctx context.Context, who Actor, p TeacherProfile) error {
	if who.Role != "teacher" {
		return ErrForbidden
	}
	p.Faculty = strings.TrimSpace(p.Faculty)
	p.Department = strings.TrimSpace(p.Department)
	p.Position = strings.TrimSpace(p.Position)
	if utf8.RuneCountInString(p.Faculty) > 80 || utf8.RuneCountInString(p.Department) > 80 || utf8.RuneCountInString(p.Position) > 80 {
		return invalidInput("学院、部门和职位分别最多填写 80 个字符")
	}
	row, err := s.db.ExecContext(ctx, "UPDATE school_profile SET faculty=?,department=?,position=? WHERE user_id=? AND role='teacher'",
		p.Faculty, p.Department, p.Position, who.ID)
	return changed(row, err)
}

// HourRecord contains read-only reporting information without proof details.
type HourRecord struct {
	EnrollmentID, TaskID, StudentID, TeacherID, EstimatedMinutes, ApprovedMinutes int32
	TaskTitle, StudentName, ClassName, TeacherName, StartsAt, Status, ApprovedAt  string
	ExportState                                                                   string
}

// HoursRecords lists school-wide records for authorized reporting roles.
func (s *Store) HoursRecords(ctx context.Context, who Actor, approvedOnly bool) ([]HourRecord, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,t.id,t.title,student.id,COALESCE(NULLIF(student.nickname,''),student.username),
		COALESCE(p.class_name,''),teacher.id,COALESCE(NULLIF(teacher.nickname,''),teacher.username),t.starts_at,
		CASE WHEN t.deleted_at IS NOT NULL AND e.status IN ('claimed','returned') THEN 'cancelled'
			WHEN e.status='claimed' AND t.starts_at>? THEN 'upcoming' ELSE e.status END,
		t.estimated_minutes,COALESCE(c.minutes,0),CASE WHEN c.enrollment_id IS NOT NULL THEN COALESCE(e.reviewed_at,'') ELSE '' END,
		COALESCE(batch.state,'')
		FROM school_enrollment e JOIN school_task t ON t.id=e.task_id
		JOIN user student ON student.id=e.student_id
		JOIN user teacher ON teacher.id=t.teacher_id
		LEFT JOIN school_profile p ON p.user_id=e.student_id
		LEFT JOIN school_credit c ON c.enrollment_id=e.id
		LEFT JOIN school_hours_export_item item ON item.enrollment_id=e.id AND item.active=1
		LEFT JOIN school_hours_export batch ON batch.id=item.export_id
		WHERE NOT ? OR (e.status='approved' AND c.enrollment_id IS NOT NULL)
		ORDER BY CASE WHEN ? THEN e.reviewed_at ELSE t.starts_at END DESC, e.id DESC`, now(), approvedOnly, approvedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []HourRecord
	for rows.Next() {
		var r HourRecord
		if err := rows.Scan(&r.EnrollmentID, &r.TaskID, &r.TaskTitle, &r.StudentID, &r.StudentName, &r.ClassName, &r.TeacherID,
			&r.TeacherName, &r.StartsAt, &r.Status, &r.EstimatedMinutes, &r.ApprovedMinutes, &r.ApprovedAt, &r.ExportState); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}
