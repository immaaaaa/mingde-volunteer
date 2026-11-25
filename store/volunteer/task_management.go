package volunteer

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
)

// TaskCoordinates points to a location explicitly selected for the task.
type TaskCoordinates struct {
	Latitude, Longitude float64
}

// TaskAttachment describes a task's managed photo or audio file.
type TaskAttachment struct {
	ID, Name, MIME string
	Size           int
}

// Publish creates a task without attachments for the existing RPC.
func (s *Store) Publish(ctx context.Context, who Actor, task Task) error {
	_, err := s.SaveTask(ctx, who, task, nil, nil)
	return err
}

// SaveTask writes task details and attachment metadata in one transaction.
func (s *Store) SaveTask(ctx context.Context, who Actor, task Task, keep []string, added []TaskAttachment) ([]string, error) {
	if who.Role != "teacher" {
		return nil, ErrForbidden
	}
	if len(keep)+len(added) > 5 {
		return nil, invalidInput("每项任务最多添加 5 个附件")
	}
	var removed []string
	err := s.transact(ctx, func(tx *sql.Tx) error {
		var original Task
		if task.ID != 0 {
			var claimed int32
			err := tx.QueryRowContext(ctx, `SELECT t.starts_at,t.deadline,
				(SELECT COUNT(*) FROM school_enrollment e WHERE e.task_id=t.id)
				FROM school_task t WHERE t.id=? AND t.teacher_id=? AND t.deleted_at IS NULL`, task.ID, who.ID).
				Scan(&original.StartsAt, &original.Deadline, &claimed)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrForbidden
			}
			if err != nil {
				return err
			}
			if task.Capacity < claimed {
				return invalidInput("招募人数不能少于已报名人数")
			}
		} else if len(keep) != 0 {
			return ErrInvalid
		}
		if err := normalizeTask(&task, original); err != nil {
			return err
		}
		if task.ReviewerStudentID != 0 {
			var eligible bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_profile p JOIN user u ON u.id=p.user_id
				WHERE p.user_id=? AND p.role='student' AND u.row_status='NORMAL' AND u.role='USER')`, task.ReviewerStudentID).Scan(&eligible)
			if err != nil {
				return err
			}
			if !eligible {
				return invalidInput("请从已启用的学生账号中选择负责人")
			}
		}
		var latitude, longitude *float64
		if task.Coordinates != nil {
			latitude, longitude = &task.Coordinates.Latitude, &task.Coordinates.Longitude
		}
		details := []any{task.Title, task.Description, task.Location, task.StartsAt, task.Deadline, task.Capacity, task.EstimatedMinutes,
			task.ReviewerStudentID, latitude, longitude}
		if task.ID == 0 {
			err := tx.QueryRowContext(ctx, `INSERT INTO school_task(title,description,location,starts_at,deadline,capacity,estimated_minutes,
				reviewer_student_id,location_lat,location_lng,teacher_id) VALUES (?,?,?,?,?,?,?,NULLIF(?,0),?,?,?) RETURNING id`,
				append(details, who.ID)...).Scan(&task.ID)
			if err != nil {
				return err
			}
		} else {
			_, err := tx.ExecContext(ctx, `UPDATE school_task SET title=?,description=?,location=?,starts_at=?,deadline=?,capacity=?,estimated_minutes=?,
				reviewer_student_id=NULLIF(?,0),location_lat=?,location_lng=? WHERE id=?`, append(details, task.ID)...)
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

func normalizeTask(task *Task, original Task) error {
	now := time.Now()
	start, err := time.Parse(time.RFC3339, task.StartsAt)
	if err != nil {
		return invalidInput("请输入有效的活动时间")
	}
	task.StartsAt = start.UTC().Format(time.RFC3339)
	if task.StartsAt != original.StartsAt && !start.After(now) {
		return invalidInput("活动时间必须晚于当前时间")
	}
	deadline, err := time.Parse(time.RFC3339, task.Deadline)
	if err != nil {
		return invalidInput("请输入有效的报名截止时间")
	}
	task.Deadline = deadline.UTC().Format(time.RFC3339)
	if task.Deadline != original.Deadline && !deadline.After(now) {
		return invalidInput("报名截止时间必须晚于当前时间")
	}
	if deadline.After(start) {
		return invalidInput("报名截止时间不能晚于活动时间")
	}
	if !validHourMinutes(task.EstimatedMinutes) {
		return invalidHours
	}
	if task.Capacity < 1 || task.Capacity > 10000 ||
		strings.TrimSpace(task.Title) == "" || len(task.Title) > 250 ||
		strings.TrimSpace(task.Description) == "" || len(task.Description) > 10000 ||
		strings.TrimSpace(task.Location) == "" || len(task.Location) > 300 {
		return ErrInvalid
	}
	if p := task.Coordinates; p != nil && (math.IsNaN(p.Latitude) || math.IsNaN(p.Longitude) ||
		math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180) {
		return invalidInput("请输入有效的地点坐标")
	}
	return nil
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
		return nil, invalidInput("附件已变化，请刷新后再试")
	}
	for _, id := range removed {
		if _, err := tx.ExecContext(ctx, "DELETE FROM school_task_attachment WHERE id=? AND task_id=?", id, taskID); err != nil {
			return nil, err
		}
	}
	return removed, nil
}

// DeleteTask removes a task from circulation and retains its enrollment history.
func (s *Store) DeleteTask(ctx context.Context, who Actor, id int32) error {
	if who.Role != "teacher" {
		return ErrForbidden
	}
	row, err := s.db.ExecContext(ctx, "UPDATE school_task SET deleted_at=? WHERE id=? AND teacher_id=? AND deleted_at IS NULL", now(), id, who.ID)
	if err := changed(row, err); errors.Is(err, ErrConflict) {
		return ErrForbidden
	} else {
		return err
	}
}

// TaskAttachment returns metadata for a file visible to an authenticated actor.
func (s *Store) TaskAttachment(ctx context.Context, who Actor, id string) (TaskAttachment, error) {
	file := TaskAttachment{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT a.name,a.mime,a.size FROM school_task_attachment a JOIN school_task t ON t.id=a.task_id
		WHERE a.id=? AND (t.deleted_at IS NULL OR ?='admin' OR t.teacher_id=? OR t.reviewer_student_id=?
			OR EXISTS(SELECT 1 FROM school_enrollment e WHERE e.task_id=t.id AND e.student_id=?))`,
		id, who.Role, who.ID, who.ID, who.ID).Scan(&file.Name, &file.MIME, &file.Size)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrForbidden
	}
	return file, err
}

// HasTaskAttachment checks whether a disk-backed file is referenced.
func (s *Store) HasTaskAttachment(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_task_attachment WHERE id=?)", id).Scan(&exists)
	return exists, err
}
