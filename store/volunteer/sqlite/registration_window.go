package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// RegistrationWindow returns the persisted automatic-approval deadline for administrators and teachers.
func (s *Store) RegistrationWindow(ctx context.Context, who school.Actor) (school.RegistrationWindow, error) {
	var result school.RegistrationWindow
	if who.Role != "admin" && who.Role != "teacher" {
		return result, school.ErrForbidden
	}
	err := s.db.QueryRowContext(ctx, "SELECT expires_at FROM school_registration_window WHERE id=1").Scan(&result.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	deadline, err := time.Parse(time.RFC3339Nano, result.ExpiresAt)
	if err != nil {
		return result, err
	}
	if remaining := time.Until(deadline); remaining > 0 {
		result.RemainingSeconds = int64(math.Ceil(remaining.Seconds()))
	}
	return result, nil
}

// SetRegistrationWindow opens a timed window, or cancels it with a zero duration; administrators and teachers may change it.
func (s *Store) SetRegistrationWindow(ctx context.Context, who school.Actor, duration time.Duration) error {
	if who.Role != "admin" && who.Role != "teacher" {
		return school.ErrForbidden
	}
	if duration < 0 || (duration > 0 && duration < time.Minute) {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		if duration == 0 {
			_, err := tx.ExecContext(ctx, "DELETE FROM school_registration_window WHERE id=1")
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO school_registration_window(id,expires_at,enabled_by) VALUES(1,?,?)
			ON CONFLICT(id) DO UPDATE SET expires_at=excluded.expires_at,enabled_by=excluded.enabled_by`,
			time.Now().UTC().Add(duration).Format(time.RFC3339Nano), who.ID)
		return err
	})
}
