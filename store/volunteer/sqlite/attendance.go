package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// EnrollmentTimes reads attendance for an authorized owner or reviewer, including retired activities.
func (s *Store) EnrollmentTimes(ctx context.Context, who school.Actor, id int32) (string, string, error) {
	var start, in, out string
	var minutes int32
	err := s.db.QueryRowContext(ctx, `SELECT t.starts_at,COALESCE(e.check_in,''),COALESCE(e.check_out,''),COALESCE(c.minutes,e.requested_minutes,t.estimated_minutes)
 FROM school_enrollment e JOIN school_task t ON t.id=e.task_id LEFT JOIN school_credit c ON c.enrollment_id=e.id WHERE e.id=? AND
 (?='admin' OR (?='teacher' AND t.teacher_id=?) OR (?='student' AND (e.student_id=? OR t.reviewer_student_id=?)))`, id, who.Role, who.Role, who.ID, who.Role, who.ID, who.ID).Scan(&start, &in, &out, &minutes)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", school.ErrForbidden
	}
	if err != nil {
		return "", "", err
	}
	if in == "" {
		in = start
		stamp, err := time.Parse(time.RFC3339, start)
		if err != nil {
			return "", "", err
		}
		out = stamp.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	}
	return in, out, nil
}

// SetAttendance stores the manually confirmed times for an approved record.
func (s *Store) SetAttendance(ctx context.Context, who school.Actor, id int32, checkIn, checkOut string) error {
	return s.SetAttendanceBatch(ctx, who, []int32{id}, checkIn, checkOut)
}

// SetAttendanceBatch updates approved records from one activity atomically.
func (s *Store) SetAttendanceBatch(ctx context.Context, who school.Actor, ids []int32, checkIn, checkOut string) error {
	if who.Role != "teacher" && who.Role != "admin" {
		return school.ErrForbidden
	}
	if len(ids) == 0 || len(ids) > 1000 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var taskID int32
		seen := make(map[int32]bool)
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return school.ErrInvalid
			}
			seen[id] = true
			if err := checkRecordEdit(ctx, tx, who, id); err != nil {
				return err
			}

			var start string
			var currentTask int32
			err := tx.QueryRowContext(ctx, `SELECT t.id,t.starts_at FROM school_enrollment e JOIN school_task t ON t.id=e.task_id
				WHERE e.id=? AND e.status='approved' AND EXISTS (SELECT 1 FROM school_credit c WHERE c.enrollment_id=e.id)`, id).Scan(&currentTask, &start)
			if errors.Is(err, sql.ErrNoRows) {
				return school.ErrConflict
			}
			if err != nil {
				return err
			}
			if taskID != 0 && taskID != currentTask {
				return school.InvalidInput("请只选择同一活动的学生")
			}
			taskID = currentTask
			in, out, err := enrollmentParticipationTimes(ctx, tx, id, checkIn, checkOut)
			if err != nil {
				return err
			}
			inTime, _ := time.Parse(time.RFC3339, in)
			outTime, _ := time.Parse(time.RFC3339, out)
			minutes := int32(outTime.Sub(inTime) / time.Minute)
			if minutes < 1 {
				return school.ErrInvalid
			}
			var old int32
			if err := tx.QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", id).Scan(&old); err != nil {
				return err
			}
			if err := revokeExportItem(ctx, tx, id, now()); err != nil {
				return err
			}
			if old != minutes {
				if _, err := tx.ExecContext(ctx, "INSERT INTO school_credit_adjustment(enrollment_id,old_minutes,new_minutes,reason,changed_by,changed_at) VALUES (?,?,?,'调整签到签退时间',?,?)", id, old, minutes, who.ID, now()); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "UPDATE school_credit SET minutes=? WHERE enrollment_id=?", minutes, id); err != nil {
					return err
				}
			}
			result, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET check_in=?,check_out=?,review_revision=review_revision+1 WHERE id=?", in, out, id)
			if err := changed(result, err); err != nil {
				return err
			}
		}
		return nil
	})
}

func attendanceTimes(start, checkIn, checkOut string) (string, string, error) {
	in, err := time.Parse(time.RFC3339, checkIn)
	if err != nil {
		return "", "", school.InvalidInput("请输入有效的签到时间")
	}
	out, err := time.Parse(time.RFC3339, checkOut)
	if err != nil || !out.After(in) || out.Sub(in) > 24*time.Hour || out.Sub(in)%time.Minute != 0 {
		return "", "", school.InvalidInput("签退时间必须晚于签到时间")
	}
	activity, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return "", "", err
	}
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	day := activity.In(zone).Format("2006-01-02")
	nextDay := activity.In(zone).AddDate(0, 0, 1).Format("2006-01-02")
	if in.In(zone).Format("2006-01-02") != day || (out.In(zone).Format("2006-01-02") != day && out.In(zone).Format("2006-01-02") != nextDay) {
		return "", "", school.InvalidInput("签到日期须为活动当天，签退日期须为当天或次日")
	}
	return in.UTC().Format(time.RFC3339), out.UTC().Format(time.RFC3339), nil
}

// MonthlyAttendance returns approved entries, including previously archived hours.
func (s *Store) MonthlyAttendance(ctx context.Context, who school.Actor, start, end time.Time) ([]school.MonthlyAttendanceEntry, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,e.student_id,`+exportProject+` AS export_project,t.description,t.location,CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END,t.estimated_minutes,
		COALESCE(d.volunteer_number,p.volunteer_number,''),COALESCE(NULLIF(u.nickname,''),u.username),
		CASE WHEN d.user_id IS NOT NULL THEN d.username WHEN h.user_id IS NOT NULL THEN COALESCE(h.student_number,'') ELSE u.username END,COALESCE(p.phone,''),
		COALESCE(e.check_in,''),COALESCE(e.check_out,''),c.minutes,e.signature
		FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id
		JOIN school_task t ON t.id=e.task_id JOIN user u ON u.id=e.student_id
		LEFT JOIN school_profile p ON p.user_id=u.id
 LEFT JOIN school_deleted_account d ON d.user_id=e.student_id
		LEFT JOIN school_historical_student h ON h.user_id=e.student_id
		LEFT JOIN school_task_position pos ON pos.id=e.position_id
		LEFT JOIN school_import_record imported ON imported.enrollment_id=e.id
		WHERE e.status='approved' AND CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END>=? AND CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END<? ORDER BY t.id,export_project,CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END,e.id`,
		start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []school.MonthlyAttendanceEntry
	for rows.Next() {
		var entry school.MonthlyAttendanceEntry
		var estimated int32
		if err := rows.Scan(&entry.TaskID, &entry.StudentID, &entry.Title, &entry.Description, &entry.Location, &entry.StartsAt, &estimated,
			&entry.Number, &entry.Name, &entry.StudentNumber, &entry.Phone, &entry.CheckIn, &entry.CheckOut, &entry.Minutes, &entry.Signature); err != nil {
			return nil, err
		}
		if entry.CheckIn == "" {
			activity, err := time.Parse(time.RFC3339, entry.StartsAt)
			if err != nil {
				return nil, err
			}
			entry.CheckIn = activity.Format(time.RFC3339)
			entry.CheckOut = activity.Add(time.Duration(entry.Minutes) * time.Minute).Format(time.RFC3339)
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// ActivityDates lists published tasks across the academy and retired tasks with approved credits.
func (s *Store) ActivityDates(ctx context.Context, who school.Actor) ([]school.ActivityDate, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.title,CASE WHEN e.repeat_entry=1 THEN MIN(e.check_in) ELSE t.starts_at END AS occurrence_start FROM school_task t
        LEFT JOIN school_enrollment e ON e.task_id=t.id AND e.repeat_entry=1
        WHERE t.deleted_at IS NULL OR EXISTS(
            SELECT 1 FROM school_enrollment approved JOIN school_credit c ON c.enrollment_id=approved.id WHERE approved.task_id=t.id)
        GROUP BY t.id,date(e.check_in,'+8 hours') ORDER BY occurrence_start DESC,t.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dates := make([]school.ActivityDate, 0)
	for rows.Next() {
		var activity school.ActivityDate
		if err := rows.Scan(&activity.ID, &activity.Title, &activity.StartsAt); err != nil {
			return nil, err
		}
		dates = append(dates, activity)
	}
	return dates, rows.Err()
}

// TaskAttendance reads the active task and its roster from one snapshot.
func (s *Store) TaskAttendance(ctx context.Context, who school.Actor, taskID int32) (school.ActivityDate, []school.AttendanceEntry, error) {
	var task school.ActivityDate
	if who.Role != "teacher" && who.Role != "admin" {
		return task, nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.title,t.starts_at,COALESCE(e.id,0),
		COALESCE(d.volunteer_number,p.volunteer_number,''),COALESCE(NULLIF(u.nickname,''),u.username,''),
		CASE WHEN d.user_id IS NOT NULL THEN d.username WHEN h.user_id IS NOT NULL THEN COALESCE(h.student_number,'') ELSE COALESCE(u.username,'') END,COALESCE(c.minutes,0)
		FROM school_task t LEFT JOIN school_enrollment e ON e.task_id=t.id
		LEFT JOIN user u ON u.id=e.student_id
		LEFT JOIN school_profile p ON p.user_id=e.student_id
 LEFT JOIN school_deleted_account d ON d.user_id=e.student_id
		LEFT JOIN school_historical_student h ON h.user_id=e.student_id
		LEFT JOIN school_credit c ON c.enrollment_id=e.id
		WHERE t.id=? AND t.deleted_at IS NULL AND (?='admin' OR t.teacher_id=?)
		ORDER BY e.id`, taskID, who.Role, who.ID)
	if err != nil {
		return task, nil, err
	}
	defer rows.Close()
	var entries []school.AttendanceEntry
	for rows.Next() {
		var enrollmentID int32
		var entry school.AttendanceEntry
		if err := rows.Scan(&task.ID, &task.Title, &task.StartsAt, &enrollmentID, &entry.Number, &entry.Name, &entry.StudentNumber, &entry.ApprovedMinutes); err != nil {
			return task, nil, err
		}
		if enrollmentID != 0 {
			entries = append(entries, entry)
		}
	}
	if err := rows.Err(); err != nil {
		return task, nil, err
	}
	if task.ID == 0 {
		return task, nil, school.ErrForbidden
	}
	return task, entries, nil
}
