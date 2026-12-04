package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// SaveTask writes task details and attachment metadata in one transaction.
func (s *Store) SaveTask(ctx context.Context, who school.Actor, task school.Task, keep []string, added []school.TaskAttachment) ([]string, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return nil, school.ErrForbidden
	}
	if len(keep)+len(added) > 5 {
		return nil, school.InvalidInput("每项任务最多添加 5 个附件")
	}
	var removed []string
	err := s.transact(ctx, func(tx *sql.Tx) error {
		var original school.Task
		if task.ID != 0 {
			var claimed int32
			err := tx.QueryRowContext(ctx, `SELECT t.starts_at,t.deadline,t.participation_start,t.participation_end,
				(SELECT COUNT(DISTINCT student_id) FROM school_enrollment e WHERE e.task_id=t.id)
				FROM school_task t WHERE t.id=? AND (t.teacher_id=? OR ?='admin') AND t.deleted_at IS NULL`, task.ID, who.ID, who.Role).
				Scan(&original.StartsAt, &original.Deadline, &original.ParticipationStart, &original.ParticipationEnd, &claimed)
			if errors.Is(err, sql.ErrNoRows) {
				return school.ErrForbidden
			}
			if err != nil {
				return err
			}
			if task.Capacity < claimed {
				return school.InvalidInput("招募人数不能少于已报名人数")
			}
		} else if len(keep) != 0 {
			return school.ErrInvalid
		}
		if !task.AllowRepeat {
			task.ParticipationStart, task.ParticipationEnd = original.ParticipationStart, original.ParticipationEnd
		}
		if err := school.NormalizeTask(&task, original, time.Now()); err != nil {
			return err
		}
		if task.ReviewerStudentID != 0 {
			var eligible bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_profile p JOIN user u ON u.id=p.user_id
				WHERE p.user_id=? AND p.role='student' AND u.row_status='NORMAL' )`, task.ReviewerStudentID).Scan(&eligible)
			if err != nil {
				return err
			}
			if !eligible {
				return school.InvalidInput("请从已启用的学生账号中选择负责人")
			}
		}
		if task.AllowRepeat && task.ID != 0 {
			var outside bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_enrollment e JOIN school_task t ON t.id=e.task_id WHERE t.id=? AND (date(COALESCE(e.check_in,t.starts_at),'+8 hours')<? OR date(COALESCE(e.check_in,t.starts_at),'+8 hours')>?))`, task.ID, task.ParticipationStart, task.ParticipationEnd).Scan(&outside); err != nil {
				return err
			}
			if outside {
				return school.InvalidInput("可参与日期范围必须包含已有参与记录")
			}
			if _, err := tx.ExecContext(ctx, `UPDATE school_enrollment SET repeat_entry=1,check_in=COALESCE(check_in,(SELECT starts_at FROM school_task WHERE id=?)),
                check_out=COALESCE(check_out,strftime('%Y-%m-%dT%H:%M:%SZ',COALESCE(check_in,(SELECT starts_at FROM school_task WHERE id=?)), '+' || COALESCE((SELECT minutes FROM school_credit WHERE enrollment_id=school_enrollment.id),requested_minutes,(SELECT estimated_minutes FROM school_task WHERE id=?)) || ' minutes')) WHERE task_id=?`, task.ID, task.ID, task.ID, task.ID); err != nil {
				return err
			}
		}
		var latitude, longitude *float64
		if task.Coordinates != nil {
			latitude, longitude = &task.Coordinates.Latitude, &task.Coordinates.Longitude
		}
		details := []any{task.Title, task.Description, task.Location, task.StartsAt, task.Deadline, task.Capacity, task.EstimatedMinutes,
			task.ReviewerStudentID, latitude, longitude, task.AllowRepeat, task.ParticipationStart, task.ParticipationEnd}
		if task.ID == 0 {
			err := tx.QueryRowContext(ctx, `INSERT INTO school_task(title,description,location,starts_at,deadline,capacity,estimated_minutes,
				reviewer_student_id,location_lat,location_lng,allow_repeat,participation_start,participation_end,teacher_id,publisher_role) VALUES (?,?,?,?,?,?,?,NULLIF(?,0),?,?,?,?,?,?,?) RETURNING id`,
				append(details, who.ID, who.Role)...).Scan(&task.ID)
			if err != nil {
				return err
			}
		} else {
			_, err := tx.ExecContext(ctx, `UPDATE school_task SET title=?,description=?,location=?,starts_at=?,deadline=?,capacity=?,estimated_minutes=?,
				reviewer_student_id=NULLIF(?,0),location_lat=?,location_lng=?,allow_repeat=?,participation_start=?,participation_end=? WHERE id=?`, append(details, task.ID)...)
			if err != nil {
				return err
			}
			removed, err = replaceTaskAttachments(ctx, tx, task.ID, keep)
			if err != nil {
				return err
			}
		}
		for _, file := range added {
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_task_attachment(id,task_id,name,mime,size) VALUES (?,?,?,?,?)",
				file.ID, task.ID, file.Name, file.MIME, file.Size); err != nil {
				return err
			}
		}
		return nil
	})
	return removed, err
}

func replaceTaskAttachments(ctx context.Context, tx *sql.Tx, taskID int32, keep []string) ([]string, error) {
	remaining := make(map[string]bool, len(keep))
	for _, id := range keep {
		remaining[id] = true
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM school_task_attachment WHERE task_id=?", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var removed []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if remaining[id] {
			delete(remaining, id)
		} else {
			removed = append(removed, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(remaining) != 0 {
		return nil, school.InvalidInput("附件已变化，请刷新后再试")
	}
	for _, id := range removed {
		if _, err := tx.ExecContext(ctx, "DELETE FROM school_task_attachment WHERE id=? AND task_id=?", id, taskID); err != nil {
			return nil, err
		}
	}
	return removed, nil
}

// SetTaskHidden controls whether students can discover and claim a task.
func (s *Store) SetTaskHidden(ctx context.Context, who school.Actor, id int32, hidden bool) error {
	if who.Role != "teacher" && who.Role != "admin" {
		return school.ErrForbidden
	}
	result, err := s.db.ExecContext(ctx, "UPDATE school_task SET hidden=? WHERE id=? AND deleted_at IS NULL AND (teacher_id=? OR ?='admin')", hidden, id, who.ID, who.Role)
	err = changed(result, err)
	if errors.Is(err, school.ErrConflict) {
		return school.ErrForbidden
	}
	return err
}

// DeleteTask removes a task from circulation and retains its enrollment history.
func (s *Store) DeleteTask(ctx context.Context, who school.Actor, id int32) error {
	if who.Role != "teacher" && who.Role != "admin" {
		return school.ErrForbidden
	}
	row, err := s.db.ExecContext(ctx, "UPDATE school_task SET deleted_at=? WHERE id=? AND (teacher_id=? OR ?='admin') AND deleted_at IS NULL", now(), id, who.ID, who.Role)
	err = changed(row, err)
	if errors.Is(err, school.ErrConflict) {
		return school.ErrForbidden
	}
	return err
}

// TaskAttachment returns metadata for a file visible to an authenticated actor.
func (s *Store) TaskAttachment(ctx context.Context, who school.Actor, id string) (school.TaskAttachment, error) {
	file := school.TaskAttachment{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT a.name,a.mime,a.size FROM school_task_attachment a JOIN school_task t ON t.id=a.task_id
		WHERE a.id=? AND ((t.deleted_at IS NULL AND (t.hidden=0 OR ?<>'student')) OR ?='admin' OR t.teacher_id=? OR t.reviewer_student_id=?
			OR EXISTS(SELECT 1 FROM school_enrollment e WHERE e.task_id=t.id AND e.student_id=?))`,
		id, who.Role, who.Role, who.ID, who.ID, who.ID).Scan(&file.Name, &file.MIME, &file.Size)
	if errors.Is(err, sql.ErrNoRows) {
		err = school.ErrForbidden
	}
	return file, err
}

// HasTaskAttachment checks whether a disk-backed file is referenced.
func (s *Store) HasTaskAttachment(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_task_attachment WHERE id=?)", id).Scan(&exists)
	return exists, err
}
