package sqlite

import (
	"context"
	"database/sql"

	school "github.com/usememos/memos/store/volunteer"
)

// VolunteerNumber returns the account's number, empty until supplied.
func (s *Store) VolunteerNumber(ctx context.Context, who school.Actor) (string, error) {
	if who.Role != "student" && who.Role != "teacher" && who.Role != "admin" {
		return "", school.ErrForbidden
	}
	var number string
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(p.volunteer_number,'') FROM user u LEFT JOIN school_profile p ON p.user_id=u.id WHERE u.id=?", who.ID).Scan(&number)
	return number, err
}

// BindVolunteerNumber saves the authenticated account's unique volunteer number.
func (s *Store) BindVolunteerNumber(ctx context.Context, who school.Actor, value string) error {
	if who.Role != "student" && who.Role != "teacher" && who.Role != "admin" {
		return school.ErrForbidden
	}
	number, err := school.NormalizeVolunteerNumber(value)
	if err != nil {
		return err
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_profile WHERE volunteer_number=? AND user_id<>?) OR EXISTS(SELECT 1 FROM school_registration WHERE volunteer_number=? AND state='pending')`, number, who.ID, number).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return school.InvalidInput("该义工号已绑定或有待审批的申请")
		}
		role := who.Role
		if role == "admin" {
			role = "teacher"
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO school_profile(user_id,role,volunteer_number) VALUES (?,?,?) ON CONFLICT(user_id) DO UPDATE SET volunteer_number=excluded.volunteer_number`, who.ID, role, number)
		return err
	})
}
