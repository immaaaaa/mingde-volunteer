package sqlite

import (
	"context"
	"database/sql"
	"errors"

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
			err := tx.QueryRowContext(ctx, `SELECT t.starts_at,t.deadline,t.participation_start,t.participation_end,t.positions_enabled,
				(SELECT COUNT(DISTINCT student_id) FROM school_enrollment e WHERE e.task_id=t.id)
				FROM school_task t WHERE t.id=? AND ((t.teacher_id=? AND t.id NOT IN (`+archivedTasks+`)) OR ?='admin') AND t.deleted_at IS NULL`, task.ID, who.ID, who.Role).
				Scan(&original.StartsAt, &original.Deadline, &original.ParticipationStart, &original.ParticipationEnd, &original.PositionsEnabled, &claimed)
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
		if err := school.NormalizeTask(&task); err != nil {
			return err
		}
		if task.ID != 0 && task.PositionsEnabled && !original.PositionsEnabled {
			var enrolled int32
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_enrollment WHERE task_id=?", task.ID).Scan(&enrolled); err != nil {
				return err
			}
			if enrolled > 0 {
				return school.InvalidInput("已有学生报名，不能开启岗位分配")
			}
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
			task.ReviewerStudentID, latitude, longitude, task.AllowRepeat, task.ParticipationStart, task.ParticipationEnd, task.PositionsEnabled}
		if task.ID == 0 {
			err := tx.QueryRowContext(ctx, `INSERT INTO school_task(title,description,location,starts_at,deadline,capacity,estimated_minutes,
				reviewer_student_id,location_lat,location_lng,allow_repeat,participation_start,participation_end,positions_enabled,teacher_id,publisher_role) VALUES (?,?,?,?,?,?,?,NULLIF(?,0),?,?,?,?,?,?,?,?) RETURNING id`,
				append(details, who.ID, who.Role)...).Scan(&task.ID)
			if err != nil {
				return err
			}
		} else {
			_, err := tx.ExecContext(ctx, `UPDATE school_task SET title=?,description=?,location=?,starts_at=?,deadline=?,capacity=?,estimated_minutes=?,
				reviewer_student_id=NULLIF(?,0),location_lat=?,location_lng=?,allow_repeat=?,participation_start=?,participation_end=?,positions_enabled=? WHERE id=?`, append(details, task.ID)...)
			if err != nil {
				return err
			}
			removed, err = replaceTaskAttachments(ctx, tx, task.ID, keep)
			if err != nil {
				return err
			}
		}
		if !task.PositionsEnabled && original.PositionsEnabled {
			var claimed int32
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM school_enrollment WHERE task_id=? AND position_id IS NOT NULL AND status<>'approved'`, task.ID).Scan(&claimed); err != nil {
				return err
			}
			if claimed > 0 {
				return school.InvalidInput("已有学生按岗位报名，不能关闭岗位分配")
			}
		}
		if err := syncTaskPositions(ctx, tx, who, task.ID, &task); err != nil {
			return err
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

// syncTaskPositions reconciles position slots with the saved activity.
func syncTaskPositions(ctx context.Context, tx *sql.Tx, who school.Actor, taskID int32, task *school.Task) error {
	type stored struct {
		startsAt, endsAt               string
		minutes, capacity, claimed, id int32
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.starts_at,p.ends_at,p.minutes,p.capacity,
		(SELECT COUNT(*) FROM school_enrollment e WHERE e.position_id=p.id) +
		(SELECT COUNT(*) FROM school_invitation_submission i WHERE i.position_id=p.id AND i.state='pending')
		FROM school_task_position p WHERE p.task_id=? AND p.deleted_at IS NULL`, taskID)
	if err != nil {
		return err
	}
	defer rows.Close()
	existing := map[int32]stored{}
	for rows.Next() {
		var item stored
		if err := rows.Scan(&item.id, &item.startsAt, &item.endsAt, &item.minutes, &item.capacity, &item.claimed); err != nil {
			return err
		}
		existing[item.id] = item
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for index := range task.Positions {
		position := &task.Positions[index]
		if position.ID == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO school_task_position(task_id,name,starts_at,ends_at,minutes,capacity,sort_order)
				VALUES (?,?,?,?,?,?,?) RETURNING id`, taskID, position.Name, position.StartsAt, position.EndsAt, position.Minutes, position.Capacity, index).Scan(&position.ID); err != nil {
				return err
			}
			continue
		}
		item, ok := existing[position.ID]
		if !ok {
			return school.InvalidInput("岗位信息已变化，请刷新后再试")
		}
		if position.Capacity < item.claimed {
			return school.InvalidInput("岗位名额不能少于已报名人数")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE school_task_position SET name=?,starts_at=?,ends_at=?,minutes=?,capacity=?,sort_order=? WHERE id=? AND task_id=?`,
			position.Name, position.StartsAt, position.EndsAt, position.Minutes, position.Capacity, index, position.ID, taskID); err != nil {
			return err
		}
		if item.startsAt != position.StartsAt || item.endsAt != position.EndsAt || item.minutes != position.Minutes {
			if err := syncPositionEnrollmentTimes(ctx, tx, who, taskID, position.ID, position.StartsAt, position.EndsAt, position.Minutes, task.AllowRepeat); err != nil {
				return err
			}
		}
		delete(existing, position.ID)
	}
	for id := range existing {
		if err := deletePosition(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// syncPositionEnrollmentTimes keeps every enrollment and approved credit aligned with its slot.
func syncPositionEnrollmentTimes(ctx context.Context, tx *sql.Tx, who school.Actor, taskID, positionID int32, startsAt, endsAt string, minutes int32, repeat bool) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,student_id,status,review_revision FROM school_enrollment WHERE position_id=? ORDER BY id", positionID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type participant struct {
		id, studentID, revision int32
		status                  string
	}
	var participants []participant
	for rows.Next() {
		var item participant
		if err := rows.Scan(&item.id, &item.studentID, &item.status, &item.revision); err != nil {
			return err
		}
		participants = append(participants, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range participants {
		in, out := startsAt, endsAt
		if repeat {
			begin, end, err := participationTimes(ctx, tx, taskID, item.studentID, item.id, startsAt, endsAt)
			if err != nil {
				return err
			}
			in, out = begin, end
		}
		if item.status == "approved" {
			if err := changeAwardTx(ctx, tx, who, item.id, item.revision, minutes, "岗位时间调整", true, in, out); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET check_in=?,check_out=?,requested_minutes=? WHERE id=?", in, out, minutes, item.id); err != nil {
			return err
		}
	}
	return nil
}

// deletePosition removes unapproved records and retains approved history behind a soft-deleted slot.
func deletePosition(ctx context.Context, tx *sql.Tx, id int32) error {
	var pending int32
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_invitation_submission WHERE position_id=? AND state='pending'", id).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return school.InvalidInput("该岗位有未审核的邀请报名，请先审核后再删除")
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,status FROM school_enrollment WHERE position_id=? ORDER BY id", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type record struct {
		id     int32
		status string
	}
	var records []record
	for rows.Next() {
		var item record
		if err := rows.Scan(&item.id, &item.status); err != nil {
			return err
		}
		records = append(records, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	approved := 0
	for _, item := range records {
		if item.status == "approved" {
			approved++
			continue
		}
		for _, table := range []string{"school_hours_export_item", "school_review_revocation", "school_credit_adjustment", "school_proof", "school_credit"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE enrollment_id=?", item.id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM school_enrollment WHERE id=?", item.id); err != nil {
			return err
		}
	}
	if approved > 0 {
		_, err := tx.ExecContext(ctx, "UPDATE school_task_position SET deleted_at=? WHERE id=?", now(), id)
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM school_task_position WHERE id=?", id)
	return err
}

// SetTaskHidden controls whether students can discover and claim a task.
func (s *Store) SetTaskHidden(ctx context.Context, who school.Actor, id int32, hidden bool) error {
	if who.Role != "teacher" && who.Role != "admin" {
		return school.ErrForbidden
	}
	result, err := s.db.ExecContext(ctx, `UPDATE school_task SET hidden=? WHERE id=? AND deleted_at IS NULL AND ((teacher_id=? AND id NOT IN (`+archivedTasks+`)) OR ?='admin')`, hidden, id, who.ID, who.Role)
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
	row, err := s.db.ExecContext(ctx, `UPDATE school_task SET deleted_at=? WHERE id=? AND ((teacher_id=? AND id NOT IN (`+archivedTasks+`)) OR ?='admin') AND deleted_at IS NULL`, now(), id, who.ID, who.Role)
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
