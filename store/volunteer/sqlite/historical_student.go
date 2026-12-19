package sqlite

import (
	"context"
	"database/sql"
	"errors"

	school "github.com/usememos/memos/store/volunteer"
)

func registrationNumberAvailable(ctx context.Context, tx *sql.Tx, username, number, name string, registrationID int32) error {
	var conflict bool
	err := tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM school_profile p LEFT JOIN school_historical_student h ON h.user_id=p.user_id
			WHERE p.volunteer_number=? AND (h.user_id IS NULL OR (h.student_number IS NULL AND NOT EXISTS (
 SELECT 1 FROM user u WHERE u.id=h.user_id AND u.nickname=? AND u.nickname<>'' AND u.row_status='ARCHIVED')) OR h.student_number<>?))
		OR EXISTS(SELECT 1 FROM school_historical_student h JOIN school_profile p ON p.user_id=h.user_id
			WHERE h.student_number=? AND p.volunteer_number<>?)
		OR EXISTS(SELECT 1 FROM school_registration WHERE volunteer_number=? AND state='pending' AND id<>?)`,
		number, name, username, username, number, number, registrationID).Scan(&conflict)
	if err == nil && conflict {
		return school.InvalidInput("义工号已绑定、有待审批申请或与学号不匹配，请联系老师核对")
	}
	return err
}

func (s *Store) approveStudent(ctx context.Context, tx *sql.Tx, r school.Registration) error {
	var id int32
	err := tx.QueryRowContext(ctx, `SELECT h.user_id FROM school_historical_student h JOIN school_profile p ON p.user_id=h.user_id
		JOIN user u ON u.id=h.user_id WHERE (h.student_number=? OR (h.student_number IS NULL AND u.nickname=?)) AND p.volunteer_number=?`, r.Username, r.Name, r.VolunteerNumber).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return s.createAccount(ctx, tx, r, "student")
	}
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE user SET username=?,password_hash=?,row_status='NORMAL',updated_ts=unixepoch()
		WHERE id=? AND row_status='ARCHIVED' AND NOT EXISTS (SELECT 1 FROM user WHERE username=? COLLATE NOCASE)`,
		r.Username, r.Hash, id, r.Username)
	if err := changed(result, err); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE school_profile SET phone=NULLIF(?,'') WHERE user_id=?", r.Phone, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM school_historical_student WHERE user_id=?", id)
	return err
}
