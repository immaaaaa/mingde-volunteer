package volunteer

import "context"

// ReviewerCandidate identifies a student eligible to review a task.
type ReviewerCandidate struct {
	ID                        int32
	Username, Name, ClassName string
}

// ReviewerCandidates lists active student accounts for the publishing teacher.
func (s *Store) ReviewerCandidates(ctx context.Context, who Actor) ([]ReviewerCandidate, error) {
	if who.Role != "teacher" {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.username,COALESCE(NULLIF(u.nickname,''),u.username),p.class_name
		FROM school_profile p JOIN user u ON u.id=p.user_id
		WHERE p.role='student' AND u.row_status='NORMAL' AND u.role='USER'
		ORDER BY p.class_name,u.nickname,u.username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var students []ReviewerCandidate
	for rows.Next() {
		var student ReviewerCandidate
		if err := rows.Scan(&student.ID, &student.Username, &student.Name, &student.ClassName); err != nil {
			return nil, err
		}
		students = append(students, student)
	}
	return students, rows.Err()
}
