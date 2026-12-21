package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// EditParticipantTimes keeps review state and identity intact while changing one attendance interval.
func (s *Store) EditParticipantTimes(ctx context.Context, who school.Actor, taskID int32, kind string, id int32, input school.ParticipantTimeEdit) error {
	if _, err := school.ApprovedMinutes(input.Minutes, input.Minutes, ""); err != nil {
		return err
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		_, owner, _, _, _, err := readActivity(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if !activityManager(who, owner) {
			return school.ErrForbidden
		}
		var checkIn, checkOut, state string
		var minutes, revision int32
		switch kind {
		case "enrollment":

			if err := checkRecordEdit(ctx, tx, who, id); err != nil {
				return err
			}
			err = tx.QueryRowContext(ctx, `SELECT COALESCE(e.check_in,t.starts_at),COALESCE(e.check_out,''),COALESCE(c.minutes,e.requested_minutes,t.estimated_minutes),e.status,e.review_revision
				FROM school_enrollment e JOIN school_task t ON t.id=e.task_id LEFT JOIN school_credit c ON c.enrollment_id=e.id WHERE e.task_id=? AND e.id=?`, taskID, id).Scan(&checkIn, &checkOut, &minutes, &state, &revision)
		case "invitation":
			err = tx.QueryRowContext(ctx, "SELECT check_in,check_out,minutes,state FROM school_invitation_submission WHERE task_id=? AND id=? AND state<>'approved'", taskID, id).Scan(&checkIn, &checkOut, &minutes, &state)
		default:
			return school.ErrInvalid
		}
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		if checkOut == "" {
			start, err := time.Parse(time.RFC3339, checkIn)
			if err != nil {
				return err
			}
			checkOut = start.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
		}
		if input.ExpectedStatus != state || input.ExpectedCheckIn != checkIn || input.ExpectedCheckOut != checkOut || input.ExpectedMinutes != minutes {
			return school.ErrConflict
		}
		if kind == "enrollment" && state == "approved" {
			return changeAwardTx(ctx, tx, who, id, revision, input.Minutes, "活动页编辑时间", true, input.CheckIn, input.CheckOut)
		}
		var in, out string
		if kind == "enrollment" {
			in, out, err = enrollmentParticipationTimes(ctx, tx, id, input.CheckIn, input.CheckOut)
		} else {
			in, out, err = participationTimes(ctx, tx, taskID, 0, 0, input.CheckIn, input.CheckOut)
		}
		if err != nil {
			return err
		}
		start, _ := time.Parse(time.RFC3339, in)
		end, _ := time.Parse(time.RFC3339, out)
		if int32(end.Sub(start)/time.Minute) != input.Minutes {
			return school.InvalidInput("签到签退时间与工时不一致")
		}
		if kind == "enrollment" {
			_, err = tx.ExecContext(ctx, "UPDATE school_enrollment SET check_in=?,check_out=?,requested_minutes=?,review_revision=review_revision+1 WHERE id=?", in, out, input.Minutes, id)
			return err
		}
		var overlap bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_invitation_submission x WHERE x.task_id=? AND x.id<>? AND x.state<>'rejected'
			AND (x.student_number=(SELECT student_number FROM school_invitation_submission WHERE id=?) OR x.volunteer_number=(SELECT volunteer_number FROM school_invitation_submission WHERE id=?))
			AND julianday(x.check_in)<julianday(?) AND julianday(x.check_out)>julianday(?))`, taskID, id, id, id, out, in).Scan(&overlap); err != nil {
			return err
		}
		if overlap {
			return school.InvalidInput("该人员已有时间重叠的参与记录")
		}
		_, err = tx.ExecContext(ctx, "UPDATE school_invitation_submission SET check_in=?,check_out=?,minutes=? WHERE id=?", in, out, input.Minutes, id)
		return err
	})
}
