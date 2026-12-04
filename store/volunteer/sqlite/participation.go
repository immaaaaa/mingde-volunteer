package sqlite

import (
	"context"
	"database/sql"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// participationTimes validates a single occurrence and reserves its non-overlapping interval.
func participationTimes(ctx context.Context, tx *sql.Tx, taskID, studentID, enrollmentID int32, checkIn, checkOut string) (string, string, error) {
	var start, first, last string
	var repeat bool
	err := tx.QueryRowContext(ctx, `SELECT starts_at,participation_start,participation_end,
 allow_repeat OR EXISTS(SELECT 1 FROM school_enrollment WHERE id=? AND repeat_entry=1) FROM school_task WHERE id=?`, enrollmentID, taskID).Scan(&start, &first, &last, &repeat)
	if err != nil {
		return "", "", err
	}
	if !repeat {
		return attendanceTimes(start, checkIn, checkOut)
	}
	// Reuse the normal same-day/next-day validation using this occurrence's date.
	in, out, err := attendanceTimes(checkIn, checkIn, checkOut)
	if err != nil {
		return "", "", err
	}
	stamp, _ := time.Parse(time.RFC3339, in)
	day := stamp.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format(time.DateOnly)
	if day < first || day > last {
		return "", "", school.InvalidInput("参与日期须在活动的可参与日期范围内")
	}
	var overlap bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_enrollment e WHERE e.task_id=? AND e.student_id=? AND e.id<>?
 AND julianday(COALESCE(e.check_in,?))<julianday(?)
 AND julianday(COALESCE(e.check_out,datetime(?, '+' || COALESCE(e.requested_minutes,(SELECT minutes FROM school_credit WHERE enrollment_id=e.id),(SELECT estimated_minutes FROM school_task WHERE id=e.task_id)) || ' minutes')))>julianday(?))`,
		taskID, studentID, enrollmentID, start, out, start, in).Scan(&overlap)
	if err != nil {
		return "", "", err
	}
	if overlap {
		return "", "", school.InvalidInput("该学生已有时间重叠的参与记录，请核对签到签退时间")
	}
	return in, out, nil
}

func enrollmentParticipationTimes(ctx context.Context, tx *sql.Tx, id int32, checkIn, checkOut string) (string, string, error) {
	var taskID, studentID int32
	if err := tx.QueryRowContext(ctx, "SELECT task_id,student_id FROM school_enrollment WHERE id=?", id).Scan(&taskID, &studentID); err != nil {
		return "", "", err
	}
	return participationTimes(ctx, tx, taskID, studentID, id, checkIn, checkOut)
}
