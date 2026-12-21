package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	school "github.com/usememos/memos/store/volunteer"
)

// DeleteParticipant permanently removes one activity record and its derived data.
func (s *Store) DeleteParticipant(ctx context.Context, who school.Actor, taskID int32, kind string, id int32) ([]string, error) {
	if kind != "enrollment" && kind != "invitation" {
		return nil, school.ErrInvalid
	}
	if kind == "invitation" {
		_, owner, _, _, _, err := readActivity(ctx, s.db, taskID)
		if err != nil {
			return nil, err
		}
		if !activityManager(who, owner) {
			return nil, school.ErrForbidden
		}
		result, err := s.db.ExecContext(ctx, "DELETE FROM school_invitation_submission WHERE task_id=? AND id=? AND state<>'approved'", taskID, id)
		err = changed(result, err)
		if err != nil {
			return nil, err
		}
		return nil, nil
	}
	proofs := []string{}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		_, owner, _, _, _, err := readActivity(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if !activityManager(who, owner) {
			return school.ErrForbidden
		}
		var studentID int32
		var title, status string
		var minutes int
		err = tx.QueryRowContext(ctx, `SELECT e.student_id,t.title,e.status,COALESCE(c.minutes,e.requested_minutes,t.estimated_minutes)
			FROM school_enrollment e JOIN school_task t ON t.id=e.task_id LEFT JOIN school_credit c ON c.enrollment_id=e.id
			WHERE e.task_id=? AND e.id=?`, taskID, id).Scan(&studentID, &title, &status, &minutes)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		if err := checkRecordEdit(ctx, tx, who, id); err != nil {
			return err
		}
		if err := revokeExportItem(ctx, tx, id, now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM school_invitation_submission WHERE enrollment_id=?", id); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "DELETE FROM school_proof WHERE enrollment_id=? RETURNING id", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var proof string
			if err := rows.Scan(&proof); err != nil {
				return err
			}
			proofs = append(proofs, proof)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, table := range []string{"school_hours_export_item", "school_review_revocation", "school_credit_adjustment", "school_credit"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE enrollment_id=?", id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM school_enrollment WHERE id=?", id); err != nil {
			return err
		}
		detail := fmt.Sprintf("活动「%s」的参与记录已被老师删除。", title)
		if status == "approved" && minutes > 0 {
			detail += fmt.Sprintf("该记录对应的 %.1f 小时工时已一并撤销。", float64(minutes)/60)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO school_notice(user_id,kind,title,detail,task_id,created_at) VALUES(?,?,?,?,?,?)`,
			studentID, "record-deleted", "参与记录已删除", detail, taskID, now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return proofs, nil
}
