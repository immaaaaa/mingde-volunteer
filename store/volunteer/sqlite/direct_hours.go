package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// EnterHours records a batch atomically, preserving existing proof and signatures.
func (s *Store) EnterHours(ctx context.Context, who school.Actor, batch school.DirectHoursBatch) error {
	return s.recordHoursBatch(ctx, who, &batch, false)
}

// ImportHours commits valid students while retaining per-student failure messages.
func (s *Store) ImportHours(ctx context.Context, who school.Actor, batch school.DirectHoursBatch) (school.DirectHoursResult, error) {
	result := school.DirectHoursResult{TaskID: batch.TaskID, Imported: []int32{}, Failed: map[int32]string{}}
	if len(batch.Entries) == 0 || len(batch.Entries) > 1000 {
		return result, school.ErrInvalid
	}
	for _, entry := range batch.Entries {
		current := batch
		current.TaskID = result.TaskID
		current.Entries = []school.DirectHoursEntry{entry}
		if err := s.recordHoursBatch(ctx, who, &current, false); err != nil {
			if errors.Is(err, school.ErrForbidden) {
				return result, err
			}
			if !errors.Is(err, school.ErrInvalid) && !errors.Is(err, school.ErrConflict) {
				return result, err
			}
			result.Failed[entry.StudentID] = err.Error()
		} else {
			result.TaskID = current.TaskID
			result.Imported = append(result.Imported, entry.StudentID)
		}
	}
	return result, nil
}

func (s *Store) recordHoursBatch(ctx context.Context, who school.Actor, batch *school.DirectHoursBatch, personal bool) error {
	if who.Role != "teacher" && who.Role != "admin" && who.Role != "student" {
		return school.ErrForbidden
	}
	if len(batch.Entries) == 0 || len(batch.Entries) > 1000 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var startsAt string
		var repeat bool
		var positionsEnabled bool
		if who.Role == "student" {
			var allowed bool
			query := "SELECT EXISTS(SELECT 1 FROM school_task WHERE id=? AND reviewer_student_id=? AND deleted_at IS NULL)"
			args := []any{batch.TaskID, who.ID}
			if personal {
				query = "SELECT EXISTS(SELECT 1 FROM school_task WHERE id=? AND deleted_at IS NULL AND (hidden=0 OR EXISTS(SELECT 1 FROM school_enrollment e WHERE e.task_id=school_task.id AND e.student_id=?)))"
			}
			if err := tx.QueryRowContext(ctx, query, args...).Scan(&allowed); err != nil {
				return err
			}
			if !allowed {
				return school.ErrForbidden
			}
		}
		if batch.TaskID == 0 {
			start, err := time.Parse(time.RFC3339, batch.StartsAt)
			if err != nil || strings.TrimSpace(batch.Title) == "" || len(batch.Title) > 250 || strings.TrimSpace(batch.Description) == "" || len(batch.Description) > 10000 {
				return school.InvalidInput("请填写活动名称、说明和有效的活动时间")
			}
			if batch.EstimatedMinutes == 0 {
				return school.ErrInvalid
			}
			if _, err := school.ApprovedMinutes(batch.EstimatedMinutes, batch.EstimatedMinutes, ""); err != nil {
				return err
			}
			startsAt = start.UTC().Format(time.RFC3339)
			err = tx.QueryRowContext(ctx, `INSERT INTO school_task(teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes,publisher_role)
				VALUES (?,?,?,'',?,?,10000,?,?) RETURNING id`, who.ID, batch.Title, batch.Description, startsAt, startsAt, batch.EstimatedMinutes, who.Role).Scan(&batch.TaskID)
			if err != nil {
				return err
			}
		} else {
			err := tx.QueryRowContext(ctx, "SELECT starts_at,allow_repeat,positions_enabled FROM school_task WHERE id=? AND deleted_at IS NULL", batch.TaskID).Scan(&startsAt, &repeat, &positionsEnabled)
			if errors.Is(err, sql.ErrNoRows) {
				return school.InvalidInput("活动不存在或已删除")
			}
			if err != nil {
				return err
			}
		}
		seen := make(map[int32]bool)
		for _, item := range batch.Entries {
			if item.StudentID <= 0 || seen[item.StudentID] || item.Minutes == 0 {
				return school.ErrInvalid
			}
			seen[item.StudentID] = true
			if _, err := school.ApprovedMinutes(item.Minutes, item.Minutes, ""); err != nil {
				return err
			}
			var eligible bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_profile p JOIN user u ON u.id=p.user_id
				WHERE p.user_id=? AND p.role='student' AND u.row_status='NORMAL' )`, item.StudentID).Scan(&eligible); err != nil {
				return err
			}
			if !eligible {
				return school.InvalidInput("学生账号不可用，请刷新后重试")
			}
			var positionStartsAt string
			if positionsEnabled {
				if item.PositionID == 0 {
					return school.InvalidInput("请选择岗位")
				}
				err := tx.QueryRowContext(ctx, "SELECT starts_at FROM school_task_position WHERE id=? AND task_id=? AND deleted_at IS NULL", item.PositionID, batch.TaskID).Scan(&positionStartsAt)
				if errors.Is(err, sql.ErrNoRows) {
					return school.InvalidInput("所选岗位无效，请刷新后重新选择")
				}
				if err != nil {
					return err
				}
			} else if item.PositionID != 0 {
				return school.InvalidInput("该活动未开启岗位")
			}
			var in, out any
			if item.CheckIn != "" || item.CheckOut != "" {
				checkIn, checkOut, err := participationTimes(ctx, tx, batch.TaskID, item.StudentID, 0, item.CheckIn, item.CheckOut)
				if err != nil {
					return err
				}
				in, out = checkIn, checkOut
			}
			if in == nil {
				start := startsAt
				if positionStartsAt != "" {
					start = positionStartsAt
				}
				stamp, err := time.Parse(time.RFC3339, start)
				if err != nil {
					return err
				}
				in = start
				out = stamp.Add(time.Duration(item.Minutes) * time.Minute).Format(time.RFC3339)
			} else {
				start, err := time.Parse(time.RFC3339, in.(string))
				if err != nil {
					return err
				}
				end, err := time.Parse(time.RFC3339, out.(string))
				if err != nil {
					return err
				}
				if int32(end.Sub(start)/time.Minute) != item.Minutes {
					return school.InvalidInput("签到签退时长与录入工时不一致")
				}
			}
			if repeat && (item.CheckIn == "" || item.CheckOut == "") {
				return school.InvalidInput("长期活动须填写本次参与的签到签退时间")
			}
			var id, revision int32
			var status string
			err := tx.QueryRowContext(ctx, "SELECT id,status,review_revision FROM school_enrollment WHERE task_id=? AND student_id=? AND ?=0 ORDER BY id DESC LIMIT 1", batch.TaskID, item.StudentID, repeat).Scan(&id, &status, &revision)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err == nil {
				if who.Role == "student" && personal && (status == "claimed" || status == "returned") {
					_, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET status='submitted',entered_by=?,requested_minutes=?,check_in=?,check_out=?,signature_required=1,review_reason='',review_revision=review_revision+1,position_id=NULLIF(?,0) WHERE id=?", who.ID, item.Minutes, in, out, item.PositionID, id)
					if err != nil {
						return err
					}
					continue
				}
				if who.Role == "student" {
					return school.InvalidInput("该学生已有活动记录，请由教师处理")
				}
				if item.Choice == "skip" {
					continue
				}
				if item.Choice != "replace" || revision != item.Revision || status != item.ExpectedStatus {
					return school.InvalidInput("学生记录已变化，请刷新并重新选择")
				}
				if status != "approved" {
					if err := checkRecordEdit(ctx, tx, who, id); err != nil {
						return err
					}
				}
				if status == "approved" {
					if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET position_id=NULLIF(?,0) WHERE id=?", item.PositionID, id); err != nil {
						return err
					}
					if err := changeAwardTx(ctx, tx, who, id, revision, item.Minutes, "直接录入调整", true, in.(string), out.(string)); err != nil {
						return err
					}
					continue
				}
				_, err = tx.ExecContext(ctx, `UPDATE school_enrollment SET status='approved',review_reason='',reviewed_by=?,reviewed_at=?,review_revision=review_revision+1,signature_required=1,
					check_in=?,check_out=?,entered_by=?,position_id=NULLIF(?,0) WHERE id=?`, who.ID, now(), in, out, who.ID, item.PositionID, id)
			} else {
				if item.Choice != "" {
					return school.ErrConflict
				}
				err = tx.QueryRowContext(ctx, `INSERT INTO school_enrollment(task_id,student_id,position_id,status,reviewed_by,reviewed_at,check_in,check_out,signature_required,repeat_entry,entered_by)
					VALUES (?,?,NULLIF(?,0),'approved',?,?,?,?,1,?,?) RETURNING id`, batch.TaskID, item.StudentID, item.PositionID, who.ID, now(), in, out, repeat, who.ID).Scan(&id)
			}
			if err != nil {
				return err
			}
			if who.Role == "student" {
				if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET status='submitted',entered_by=?,requested_minutes=?,reviewed_by=NULL,reviewed_at=NULL WHERE id=?", who.ID, item.Minutes, id); err != nil {
					return err
				}
				continue
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO school_credit(enrollment_id,minutes) VALUES (?,?)", id, item.Minutes); err != nil {
				return err
			}
		}
		return nil
	})
}

// SignEnrollment adds a signature to the student's own unsigned approved record.
func (s *Store) SignEnrollment(ctx context.Context, who school.Actor, id int32, signature []byte) error {
	if who.Role != "student" {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE school_enrollment SET signature=?
		WHERE id=? AND student_id=? AND status='approved' AND signature_required=1 AND signature IS NULL`, signature, id, who.ID)
		if err := changed(result, err); err != nil {
			return err
		}
		var pending bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_hours_export_item i JOIN school_hours_export b ON b.id=i.export_id WHERE i.enrollment_id=? AND i.active=1 AND b.state='pending')`, id).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return revokeExportItem(ctx, tx, id, now())
		}
		return nil
	})
}

// RequestHours submits the authenticated student's own award for staff approval.
func (s *Store) RequestHours(ctx context.Context, who school.Actor, batch school.DirectHoursBatch) error {
	if who.Role != "student" || batch.TaskID < 1 || len(batch.Entries) != 1 {
		return school.ErrForbidden
	}
	batch.Entries[0].StudentID = who.ID
	batch.Entries[0].Choice = ""
	return s.recordHoursBatch(ctx, who, &batch, true)
}
