package volunteer

import (
	"context"
	"database/sql"
	"strings"
)

func normalizeVolunteerNumber(value string) (string, error) {
	number := strings.TrimSpace(value)
	if len(number) > 40 || strings.Trim(number, "@-_") == "" || strings.Trim(number, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ@-_") != "" {
		return "", invalidInput("请填写有效义工号，最多 40 个字符")
	}
	return number, nil
}

func requireAvailableVolunteerNumber(ctx context.Context, tx *sql.Tx, number string, registrationID int32) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_profile WHERE volunteer_number=?) OR
		EXISTS(SELECT 1 FROM school_registration WHERE volunteer_number=? AND state='pending' AND id!=?)`,
		number, number, registrationID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return invalidInput("该义工号已绑定或有待审批的申请")
	}
	return nil
}

// VolunteerNumber returns the student's binding, empty for legacy accounts until bound.
func (s *Store) VolunteerNumber(ctx context.Context, who Actor) (string, error) {
	if who.Role != "student" {
		return "", ErrForbidden
	}
	var number string
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(volunteer_number,'') FROM school_profile WHERE user_id=? AND role='student'", who.ID).Scan(&number)
	return number, err
}

// BindVolunteerNumber lets a legacy student supply their missing number once.
func (s *Store) BindVolunteerNumber(ctx context.Context, who Actor, value string) error {
	if who.Role != "student" {
		return ErrForbidden
	}
	number, err := normalizeVolunteerNumber(value)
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
