package sqlite

import (
	"context"

	school "github.com/usememos/memos/store/volunteer"
)

// ReviewerCandidates lists active student accounts for the publishing teacher.
func (s *Store) ReviewerCandidates(ctx context.Context, who school.Actor) ([]school.ReviewerCandidate, error) {
	if who.Role == "student" {
		var allowed bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_task WHERE reviewer_student_id=? AND deleted_at IS NULL)", who.ID).Scan(&allowed); err != nil {
			return nil, err
		}
		if !allowed {
			return nil, school.ErrForbidden
		}
	} else if who.Role != "teacher" && who.Role != "admin" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.username,COALESCE(NULLIF(u.nickname,''),u.username),p.class_name
		FROM school_profile p JOIN user u ON u.id=p.user_id
		WHERE p.role='student' AND u.row_status='NORMAL'
		ORDER BY p.class_name,u.nickname,u.username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var students []school.ReviewerCandidate
	for rows.Next() {
		var student school.ReviewerCandidate
		if err := rows.Scan(&student.ID, &student.Username, &student.Name, &student.ClassName); err != nil {
			return nil, err
		}
		students = append(students, student)
	}
	return students, rows.Err()
}
