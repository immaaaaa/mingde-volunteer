package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// AdjustHours changes an approved award and invalidates affected export snapshots.
func (s *Store) AdjustHours(ctx context.Context, who school.Actor, id, revision, minutes int32, reason string, align ...bool) error {
	return s.changeAward(ctx, who, id, revision, minutes, reason, len(align) > 0 && align[0], "", "")
}

// AdjustHoursWithTimes stores one consistent award and attendance change atomically.
func (s *Store) AdjustHoursWithTimes(ctx context.Context, who school.Actor, id, revision, minutes int32, reason, checkIn, checkOut string) error {
	return s.changeAward(ctx, who, id, revision, minutes, reason, true, checkIn, checkOut)
}

func (s *Store) changeAward(ctx context.Context, who school.Actor, id, revision, minutes int32, reason string, aligned bool, checkIn, checkOut string) error {
	if who.Role != "teacher" && who.Role != "admin" {
		return school.ErrForbidden
	}
	if minutes == 0 {
		return school.InvalidInput("请输入 0.1 至 24 小时的工时，以 0.1 小时递增")
	}
	if _, err := school.ApprovedMinutes(minutes, minutes, ""); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 2000 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		return changeAwardTx(ctx, tx, who, id, revision, minutes, reason, aligned, checkIn, checkOut)
	})
}

// changeAwardTx preserves the enrollment and invalidates exports within the caller's transaction.
func changeAwardTx(ctx context.Context, tx *sql.Tx, who school.Actor, id, revision, minutes int32, reason string, aligned bool, checkIn, checkOut string) error {
	if err := checkRecordEdit(ctx, tx, who, id); err != nil {
		return err
	}

	var oldMinutes int32
	err := tx.QueryRowContext(ctx, `SELECT c.minutes FROM school_credit c JOIN school_enrollment e ON e.id=c.enrollment_id
			WHERE e.id=? AND e.status='approved' AND e.review_revision=?`, id, revision).Scan(&oldMinutes)
	if errors.Is(err, sql.ErrNoRows) {
		return school.ErrConflict
	}
	if err != nil {
		return err
	}
	var repeated bool
	if err := tx.QueryRowContext(ctx, "SELECT repeat_entry FROM school_enrollment WHERE id=?", id).Scan(&repeated); err != nil {
		return err
	}
	if repeated {
		aligned = true
	}
	if oldMinutes == minutes && !aligned {
		return nil
	}
	if aligned && (checkIn != "" || checkOut != "") {
		in, out, err := enrollmentParticipationTimes(ctx, tx, id, checkIn, checkOut)
		if err != nil {
			return err
		}
		begin, _ := time.Parse(time.RFC3339, in)
		end, _ := time.Parse(time.RFC3339, out)
		if int32(end.Sub(begin)/time.Minute) != minutes {
			return school.InvalidInput("签到签退时长与工时不一致")
		}
		if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET check_in=?,check_out=? WHERE id=?", in, out, id); err != nil {
			return err
		}
	} else if aligned {
		var start string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(e.check_in,t.starts_at) FROM school_enrollment e JOIN school_task t ON t.id=e.task_id WHERE e.id=?`, id).Scan(&start); err != nil {
			return err
		}
		stamp, err := time.Parse(time.RFC3339, start)
		if err != nil {
			return err
		}
		end := stamp.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
		if _, _, err := enrollmentParticipationTimes(ctx, tx, id, start, end); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET check_in=?,check_out=? WHERE id=?", start, end, id); err != nil {
			return err
		}
	}
	at := now()
	if err := revokeExportItem(ctx, tx, id, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO school_credit_adjustment(enrollment_id,old_minutes,new_minutes,reason,changed_by,changed_at)
			VALUES (?,?,?,?,?,?)`, id, oldMinutes, minutes, reason, who.ID, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE school_credit SET minutes=? WHERE enrollment_id=?", minutes, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE school_enrollment SET review_revision=review_revision+1 WHERE id=?", id)
	return err
}
