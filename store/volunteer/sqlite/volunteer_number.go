package sqlite

import (
	"context"
	"database/sql"

	school "github.com/usememos/memos/store/volunteer"
)

func requireAvailableVolunteerNumber(ctx context.Context, tx *sql.Tx, number string, registrationID int32) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_profile WHERE volunteer_number=?) OR
		EXISTS(SELECT 1 FROM school_registration WHERE volunteer_number=? AND state='pending' AND id!=?)`,
		number, number, registrationID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return school.InvalidInput("该义工号已绑定或有待审批的申请")
	}
	return nil
}

// VolunteerNumber returns the student's binding, empty for legacy accounts until bound.
func (s *Store) VolunteerNumber(ctx context.Context, who school.Actor) (string, error) {
	if who.Role != "student" {
		return "", school.ErrForbidden
	}
	var number string
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(volunteer_number,'') FROM school_profile WHERE user_id=? AND role='student'", who.ID).Scan(&number)
	return number, err
}

// BindVolunteerNumber lets a legacy student supply their missing number once.
func (s *Store) BindVolunteerNumber(ctx context.Context, who school.Actor, value string) error {
	if who.Role != "student" {
		return school.ErrForbidden
	}
	number, err := school.NormalizeVolunteerNumber(value)
	if err != nil {
		return err
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		if err := requireAvailableVolunteerNumber(ctx, tx, number, 0); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE school_profile SET volunteer_number=? WHERE user_id=? AND role='student' AND volunteer_number IS NULL`, number, who.ID)
		return changed(result, err)
	})
}
