package sqlite

import (
	"context"
	"database/sql"
	"errors"

	school "github.com/usememos/memos/store/volunteer"
)

// StudentPhone returns the authenticated student's phone number.
func (s *Store) StudentPhone(ctx context.Context, who school.Actor) (string, error) {
	if who.Role != "student" {
		return "", school.ErrForbidden
	}
	var phone string
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(phone,'') FROM school_profile WHERE user_id=? AND role='student'", who.ID).Scan(&phone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", school.ErrForbidden
	}
	return phone, err
}

// SetStudentPhone updates the authenticated student's phone number.
func (s *Store) SetStudentPhone(ctx context.Context, who school.Actor, value string) error {
	if who.Role != "student" {
		return school.ErrForbidden
	}
	phone, err := school.NormalizePhone(value)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE school_profile SET phone=? WHERE user_id=? AND role='student'", phone, who.ID)
	return changed(result, err)
}
