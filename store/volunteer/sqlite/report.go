package sqlite

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	school "github.com/usememos/memos/store/volunteer"
)

// TeacherProfile returns the authenticated teacher's details.
func (s *Store) TeacherProfile(ctx context.Context, who school.Actor) (school.TeacherProfile, error) {
	var p school.TeacherProfile
	if who.Role != "teacher" {
		return p, school.ErrForbidden
	}
	err := s.db.QueryRowContext(ctx, "SELECT faculty,department,position FROM school_profile WHERE user_id=? AND role='teacher'", who.ID).
		Scan(&p.Faculty, &p.Department, &p.Position)
	return p, err
}

// UpdateTeacherProfile updates only the authenticated teacher's details.
func (s *Store) UpdateTeacherProfile(ctx context.Context, who school.Actor, p school.TeacherProfile) error {
	if who.Role != "teacher" {
		return school.ErrForbidden
	}
	p.Faculty = strings.TrimSpace(p.Faculty)
	p.Department = strings.TrimSpace(p.Department)
	p.Position = strings.TrimSpace(p.Position)
	if utf8.RuneCountInString(p.Faculty) > 80 || utf8.RuneCountInString(p.Department) > 80 || utf8.RuneCountInString(p.Position) > 80 {
		return school.InvalidInput("学院、部门和职位分别最多填写 80 个字符")
	}
	row, err := s.db.ExecContext(ctx, "UPDATE school_profile SET faculty=?,department=?,position=? WHERE user_id=? AND role='teacher'",
		p.Faculty, p.Department, p.Position, who.ID)
	return changed(row, err)
}

// HoursRecords lists school-wide records for authorized reporting roles.
func (s *Store) HoursRecords(ctx context.Context, who school.Actor, approvedOnly bool) ([]school.HourRecord, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,t.id,t.title,student.id,COALESCE(NULLIF(student.nickname,''),student.username),
		COALESCE(p.class_name,''),teacher.id,COALESCE(NULLIF(teacher.nickname,''),teacher.username),CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END,
		CASE WHEN t.deleted_at IS NOT NULL AND e.status IN ('claimed','returned') THEN 'cancelled'
			WHEN e.status='claimed' AND CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END>? THEN 'upcoming' ELSE e.status END,
		t.estimated_minutes,COALESCE(c.minutes,0),CASE WHEN c.enrollment_id IS NOT NULL THEN COALESCE(e.reviewed_at,'') ELSE '' END,
		CASE WHEN ir.enrollment_id IS NOT NULL THEN 'archived' ELSE COALESCE(batch.state,'') END,CASE WHEN d.user_id IS NOT NULL THEN d.username WHEN h.user_id IS NULL THEN student.username ELSE COALESCE(h.student_number,'') END,
		COALESCE(d.volunteer_number,p.volunteer_number,''),e.review_revision,(e.status IN ('approved','returned') AND (?='admin' OR e.id NOT IN (`+archivedRecords+`))),COALESCE(e.check_in,''),COALESCE(e.check_out,'')
		FROM school_enrollment e JOIN school_task t ON t.id=e.task_id
		JOIN user student ON student.id=e.student_id
		JOIN user teacher ON teacher.id=t.teacher_id
		LEFT JOIN school_profile p ON p.user_id=e.student_id
 LEFT JOIN school_deleted_account d ON d.user_id=e.student_id
		LEFT JOIN school_historical_student h ON h.user_id=e.student_id
		LEFT JOIN school_credit c ON c.enrollment_id=e.id
		LEFT JOIN school_import_record ir ON ir.enrollment_id=e.id
		LEFT JOIN school_hours_export batch ON batch.id=(
			SELECT i.export_id FROM school_hours_export_item i JOIN school_hours_export b ON b.id=i.export_id
			WHERE i.enrollment_id=e.id AND i.active=1 ORDER BY (b.state='archived') DESC,i.export_id DESC LIMIT 1
		)
		WHERE NOT ? OR (e.status='approved' AND c.enrollment_id IS NOT NULL)
		ORDER BY CASE WHEN ? THEN e.reviewed_at ELSE CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END END DESC, e.id DESC`, now(), who.Role, approvedOnly, approvedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []school.HourRecord
	for rows.Next() {
		var r school.HourRecord
		if err := rows.Scan(&r.EnrollmentID, &r.TaskID, &r.TaskTitle, &r.StudentID, &r.StudentName, &r.ClassName, &r.TeacherID,
			&r.TeacherName, &r.StartsAt, &r.Status, &r.EstimatedMinutes, &r.ApprovedMinutes, &r.ApprovedAt, &r.ExportState,
			&r.StudentUsername, &r.VolunteerNumber, &r.ReviewRevision, &r.CanRevokeReview, &r.CheckIn, &r.CheckOut); err != nil {
			return nil, err
		}
		if r.Status == "approved" && r.CheckIn == "" {
			start, err := time.Parse(time.RFC3339, r.StartsAt)
			if err != nil {
				return nil, err
			}
			r.CheckIn = start.Format(time.RFC3339)
			r.CheckOut = start.Add(time.Duration(r.ApprovedMinutes) * time.Minute).Format(time.RFC3339)
		}
		records = append(records, r)
	}
	return records, rows.Err()
}
