package sqlite

import (
	"context"
	"database/sql"
	"errors"

	school "github.com/usememos/memos/store/volunteer"
)

// RevokeReview restores a reviewed submission without losing the original decision or the student's proof.
func (s *Store) RevokeReview(ctx context.Context, who school.Actor, enrollmentID, reviewRevision int32) error {
	if enrollmentID <= 0 || reviewRevision < 0 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		if err := checkRecordEdit(ctx, tx, who, enrollmentID); err != nil {
			return err
		}

		var studentID, delegateID, revision, enteredBy int32
		var status string
		err := tx.QueryRowContext(ctx, `SELECT e.student_id,COALESCE(t.reviewer_student_id,0),e.status,e.review_revision,COALESCE(e.entered_by,0)
			FROM school_enrollment e JOIN school_task t ON t.id=e.task_id WHERE e.id=?`, enrollmentID).
			Scan(&studentID, &delegateID, &status, &revision, &enteredBy)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrForbidden
		}
		if err != nil {
			return err
		}
		if who.Role != "admin" && who.Role != "teacher" && (who.Role != "student" || who.ID != delegateID || who.ID == studentID) {
			return school.ErrForbidden
		}
		if who.Role == "student" && enteredBy != 0 {
			return school.ErrForbidden
		}
		if revision != reviewRevision || (status != "approved" && status != "returned") {
			return school.ErrConflict
		}
		at := now()
		if _, err = tx.ExecContext(ctx, `INSERT INTO school_review_revocation
			(enrollment_id,review_revision,status,minutes,review_reason,reviewed_by,reviewed_at,revoked_by,revoked_at)
			SELECT e.id,e.review_revision,e.status,COALESCE(c.minutes,0),e.review_reason,e.reviewed_by,e.reviewed_at,?,?
			FROM school_enrollment e LEFT JOIN school_credit c ON c.enrollment_id=e.id WHERE e.id=?`, who.ID, at, enrollmentID); err != nil {
			return err
		}
		if status == "approved" {
			if err = revokeExportItem(ctx, tx, enrollmentID, at); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "DELETE FROM school_credit WHERE enrollment_id=?", enrollmentID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE school_enrollment SET status='submitted',review_reason='',reviewed_by=NULL,reviewed_at=NULL
			WHERE id=?`, enrollmentID)
		return err
	})
}

func revokeExportItem(ctx context.Context, tx *sql.Tx, enrollmentID int32, at string) error {
	const batches = `SELECT export_id FROM school_hours_export_item WHERE enrollment_id=? AND active=1`
	if _, err := tx.ExecContext(ctx, `UPDATE school_hours_export SET invalidated_at=?
		WHERE state='archived' AND id IN (`+batches+`)`, at, enrollmentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE school_hours_export SET state='restored',changed_at=?,invalidated_at=?
		WHERE state='pending' AND id IN (`+batches+`)`, at, at, enrollmentID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE school_hours_export_item SET active=0 WHERE export_id IN
		(SELECT id FROM school_hours_export WHERE state='restored' AND id IN (`+batches+`))`, enrollmentID)
	return err
}
