package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// Claim inserts one signed participation while holding the SQLite write transaction.
func (s *Store) Claim(ctx context.Context, who school.Actor, taskID int32, signature []byte, times ...string) error {
	if who.Role != "student" {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var repeat, eligible, positioned bool
		err := tx.QueryRowContext(ctx, `SELECT t.allow_repeat,t.positions_enabled,
            t.hidden=0 AND t.deleted_at IS NULL AND t.deadline>? AND
            ((SELECT COUNT(DISTINCT e.student_id) FROM school_enrollment e WHERE e.task_id=t.id)<t.capacity OR EXISTS(SELECT 1 FROM school_enrollment e WHERE e.task_id=t.id AND e.student_id=?))
            FROM school_task t WHERE t.id=?`, now(), who.ID, taskID).Scan(&repeat, &positioned, &eligible)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		if !eligible {
			return school.ErrConflict
		}
		if positioned {
			return school.InvalidInput("请选择岗位后报名")
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=?)", taskID, who.ID).Scan(&exists); err != nil {
			return err
		}
		if !repeat && exists {
			return school.ErrConflict
		}
		var in, out, requested any
		if repeat {
			if len(times) != 2 {
				return school.InvalidInput("请填写本次参与的签到签退时间")
			}
			begin, end, err := participationTimes(ctx, tx, taskID, who.ID, 0, times[0], times[1])
			if err != nil {
				return err
			}
			in, out = begin, end
			stamp, _ := time.Parse(time.RFC3339, begin)
			finish, _ := time.Parse(time.RFC3339, end)
			requested = int32(finish.Sub(stamp) / time.Minute)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO school_enrollment(task_id,student_id,signature,signature_required,check_in,check_out,requested_minutes,repeat_entry) VALUES (?,?,?,1,?,?,?,?)`, taskID, who.ID, signature, in, out, requested, repeat)
		return err
	})
}

// ClaimPosition inserts one signed enrollment for a chosen position slot.
func (s *Store) ClaimPosition(ctx context.Context, who school.Actor, taskID, positionID int32, signature []byte) error {
	if who.Role != "student" {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var name, startsAt, endsAt string
		var minutes, capacity, claimed int32
		var eligible, repeat bool
		err := tx.QueryRowContext(ctx, `SELECT p.name,p.starts_at,p.ends_at,p.minutes,p.capacity,t.allow_repeat,
			t.hidden=0 AND t.deleted_at IS NULL AND t.deadline>? AND t.positions_enabled AND p.deleted_at IS NULL AND p.ends_at>?,
			(SELECT COUNT(*) FROM school_enrollment e WHERE e.position_id=p.id) +
			(SELECT COUNT(*) FROM school_invitation_submission i WHERE i.position_id=p.id AND i.state='pending')
			FROM school_task_position p JOIN school_task t ON t.id=p.task_id WHERE p.id=? AND p.task_id=? AND p.deleted_at IS NULL`,
			now(), now(), positionID, taskID).Scan(&name, &startsAt, &endsAt, &minutes, &capacity, &repeat, &eligible, &claimed)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		if !eligible || claimed >= capacity {
			return school.ErrConflict
		}
		var exists bool
		if repeat {
			err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=? AND position_id=?)", taskID, who.ID, positionID).Scan(&exists)
		} else {
			err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=?)", taskID, who.ID).Scan(&exists)
		}
		if err != nil {
			return err
		}
		if exists {
			return school.ErrConflict
		}
		if repeat {
			begin, end, err := participationTimes(ctx, tx, taskID, who.ID, 0, startsAt, endsAt)
			if err != nil {
				return err
			}
			startsAt, endsAt = begin, end
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO school_enrollment(task_id,student_id,position_id,signature,signature_required,check_in,check_out,requested_minutes,repeat_entry)
			VALUES (?,?,?,?,1,?,?,?,?)`, taskID, who.ID, positionID, signature, startsAt, endsAt, minutes, repeat)
		return err
	})
}

// CancelClaim releases an unsubmitted enrollment owned by the student.
func (s *Store) CancelClaim(ctx context.Context, who school.Actor, id int32) error {
	if who.Role != "student" {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `DELETE FROM school_enrollment WHERE id=? AND student_id=? AND status='claimed'
			AND NOT EXISTS(SELECT 1 FROM school_proof WHERE enrollment_id=school_enrollment.id)
			AND NOT EXISTS(SELECT 1 FROM school_hours_export_item WHERE enrollment_id=school_enrollment.id)
			AND NOT EXISTS(SELECT 1 FROM school_review_revocation WHERE enrollment_id=school_enrollment.id)
			AND NOT EXISTS(SELECT 1 FROM school_credit_adjustment WHERE enrollment_id=school_enrollment.id)
			AND NOT EXISTS(SELECT 1 FROM school_credit WHERE enrollment_id=school_enrollment.id)`, id, who.ID)
		return changed(result, err)
	})
}

// Submit records proof metadata and moves an enrollment into review.
func (s *Store) Submit(ctx context.Context, who school.Actor, id int32, description string, proofs []school.Proof) ([]string, error) {
	if who.Role != "student" {
		return nil, school.ErrForbidden
	}
	if strings.TrimSpace(description) == "" || len(description) > 10000 {
		return nil, school.ErrInvalid
	}
	var replaced []string
	err := s.transact(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE school_enrollment SET status='submitted',description=?
			WHERE id=? AND student_id=? AND status IN ('claimed','returned')
				AND EXISTS(SELECT 1 FROM school_task t WHERE t.id=school_enrollment.task_id AND t.deleted_at IS NULL)`, description, id, who.ID)
		if err := changed(result, err); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "DELETE FROM school_proof WHERE enrollment_id=? RETURNING id", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				return err
			}
			replaced = append(replaced, key)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, proof := range proofs {
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_proof VALUES (?,?,?,?)", proof.ID, id, proof.MIME, proof.Size); err != nil {
				return err
			}
		}
		return nil
	})
	return replaced, err
}

// Review returns a submission or credits it exactly once.
func (s *Store) Review(ctx context.Context, who school.Actor, id int32, approve bool, minutes int32, reason string, times ...string) error {
	if who.Role != "teacher" && who.Role != "admin" && who.Role != "student" {
		return school.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 2000 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var owner, estimate, delegate, student, enteredBy int32
		var status string
		err := tx.QueryRowContext(ctx, `SELECT t.teacher_id,COALESCE(e.requested_minutes,t.estimated_minutes),e.status,COALESCE(t.reviewer_student_id,0),e.student_id,COALESCE(e.entered_by,0)
			FROM school_enrollment e JOIN school_task t ON e.task_id=t.id WHERE e.id=?`, id).Scan(&owner, &estimate, &status, &delegate, &student, &enteredBy)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrForbidden
		}
		if err != nil {
			return err
		}
		if who.Role != "admin" && (who.Role != "teacher" || who.ID != owner) &&
			(who.Role != "student" || who.ID != delegate || who.ID == student) {
			return school.ErrForbidden
		}
		if who.Role == "student" && enteredBy != 0 {
			return school.ErrForbidden
		}
		if err := checkRecordEdit(ctx, tx, who, id); err != nil {
			return err
		}
		if status != "submitted" {
			return school.ErrConflict
		}
		state := "returned"
		if approve {
			award, err := school.ApprovedMinutes(estimate, minutes, reason)
			if err != nil {
				return err
			}
			if len(times) > 0 {
				if len(times) != 2 {
					return school.ErrInvalid
				}
				in, out, err := enrollmentParticipationTimes(ctx, tx, id, times[0], times[1])
				if err != nil {
					return err
				}
				begin, _ := time.Parse(time.RFC3339, in)
				end, _ := time.Parse(time.RFC3339, out)
				if int32(end.Sub(begin)/time.Minute) != award {
					return school.InvalidInput("签到签退时长与批准工时不一致")
				}
				if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET check_in=?,check_out=? WHERE id=?", in, out, id); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_credit VALUES (?,?)", id, award); err != nil {
				return err
			}
			var start sql.NullString
			if err := tx.QueryRowContext(ctx, "SELECT check_in FROM school_enrollment WHERE id=?", id).Scan(&start); err != nil {
				return err
			}
			if start.Valid {
				stamp, err := time.Parse(time.RFC3339, start.String)
				if err != nil {
					return err
				}
				end := stamp.Add(time.Duration(award) * time.Minute).Format(time.RFC3339)
				if _, _, err := enrollmentParticipationTimes(ctx, tx, id, start.String, end); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "UPDATE school_enrollment SET check_out=? WHERE id=?", end, id); err != nil {
					return err
				}
			}
			state = "approved"
		} else if reason == "" {
			return school.ErrInvalid
		}
		_, err = tx.ExecContext(ctx, `UPDATE school_enrollment SET status=?,review_reason=?,reviewed_by=?,reviewed_at=?,review_revision=review_revision+1
			WHERE id=?`, state, reason, who.ID, now(), id)
		return err
	})
}

// Tasks returns activities visible to the actor.
func (s *Store) Tasks(ctx context.Context, who school.Actor) ([]school.Task, error) {
	current := now()
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.title,t.description,t.location,t.starts_at,t.deadline,t.capacity,t.estimated_minutes,
		COUNT(DISTINCT e.student_id),u.nickname, ?='student' AND t.hidden=0 AND t.deadline>? AND (COUNT(DISTINCT e.student_id)<t.capacity OR (t.allow_repeat=1 AND EXISTS(SELECT 1 FROM school_enrollment mine WHERE mine.task_id=t.id AND mine.student_id=?))) AND
		(t.allow_repeat=1 OR NOT EXISTS(SELECT 1 FROM school_enrollment mine WHERE mine.task_id=t.id AND mine.student_id=?)),
		COALESCE(t.reviewer_student_id,0),COALESCE(NULLIF(reviewer.nickname,''),reviewer.username,''),
		t.location_lat,t.location_lng,t.hidden, (?='admin' OR (?='teacher' AND t.teacher_id=? AND t.id NOT IN (`+archivedTasks+`))),COALESCE((SELECT json_group_array(json_object('id',a.id,'name',a.name,'mime',a.mime,'size',a.size))
			FROM school_task_attachment a WHERE a.task_id=t.id),'[]'),t.allow_repeat,t.participation_start,t.participation_end,t.positions_enabled
		FROM school_task t JOIN user u ON u.id=t.teacher_id LEFT JOIN school_enrollment e ON e.task_id=t.id
		LEFT JOIN user reviewer ON reviewer.id=t.reviewer_student_id
		WHERE t.deleted_at IS NULL AND (?<>'student' OR t.hidden=0 OR t.reviewer_student_id=?) GROUP BY t.id ORDER BY t.id DESC`, who.Role, current, who.ID, who.ID, who.Role, who.Role, who.ID, who.Role, who.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []school.Task
	for rows.Next() {
		var t school.Task
		var latitude, longitude sql.NullFloat64
		var attachments []byte
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Location, &t.StartsAt, &t.Deadline, &t.Capacity, &t.EstimatedMinutes,
			&t.Claimed, &t.TeacherName, &t.CanClaim, &t.ReviewerStudentID, &t.ReviewerName, &latitude, &longitude, &t.Hidden, &t.CanEdit, &attachments, &t.AllowRepeat, &t.ParticipationStart, &t.ParticipationEnd, &t.PositionsEnabled); err != nil {
			return nil, err
		}
		claimUntil := t.Deadline
		if t.PositionsEnabled {
			viewer := int32(0)
			if who.Role == "student" {
				viewer = who.ID
			}
			if t.Positions, err = loadTaskPositions(ctx, s.db, t.ID, viewer); err != nil {
				return nil, err
			}
			var claimed int32
			var latestEnd string
			canClaim := false
			for _, position := range t.Positions {
				claimed += position.Claimed
				latestEnd = max(latestEnd, position.EndsAt)
				if position.EndsAt > current && position.Claimed < position.Capacity && (t.AllowRepeat || !position.ClaimedByMe) {
					canClaim = true
				}
			}
			t.Claimed, t.CanClaim = claimed, t.CanClaim && canClaim
			claimUntil = min(claimUntil, latestEnd)
		}
		if who.Role == "student" && claimUntil <= current {
			t.Hidden = true
		}
		if latitude.Valid && longitude.Valid {
			t.Coordinates = &school.TaskCoordinates{Latitude: latitude.Float64, Longitude: longitude.Float64}
		}
		if err := json.Unmarshal(attachments, &t.Attachments); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

// positionQuerier is the query surface shared by the store and its transactions.
type positionQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// loadTaskPositions returns active slots with enrollment and invitation reservations and the viewer's claim state.
func loadTaskPositions(ctx context.Context, db positionQuerier, taskID, studentID int32) ([]school.TaskPosition, error) {
	rows, err := db.QueryContext(ctx, `SELECT p.id,p.name,p.starts_at,p.ends_at,p.minutes,p.capacity,
		(SELECT COUNT(*) FROM school_enrollment e WHERE e.position_id=p.id) +
		(SELECT COUNT(*) FROM school_invitation_submission i WHERE i.position_id=p.id AND i.state='pending'),
		EXISTS(SELECT 1 FROM school_enrollment e WHERE e.position_id=p.id AND e.student_id=?)
		FROM school_task_position p WHERE p.task_id=? AND p.deleted_at IS NULL ORDER BY p.sort_order,p.id`, studentID, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	positions := make([]school.TaskPosition, 0)
	for rows.Next() {
		var p school.TaskPosition
		if err := rows.Scan(&p.ID, &p.Name, &p.StartsAt, &p.EndsAt, &p.Minutes, &p.Capacity, &p.Claimed, &p.ClaimedByMe); err != nil {
			return nil, err
		}
		positions = append(positions, p)
	}
	return positions, rows.Err()
}

// Enrollments returns the actor's regular enrollment view or its delegated review queue.
func (s *Store) Enrollments(ctx context.Context, who school.Actor, delegated bool) ([]school.Enrollment, error) {
	scope := who.Role
	if delegated {
		if who.Role != "student" {
			return nil, school.ErrForbidden
		}
		scope = "delegate"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,t.id,t.title,u.nickname,
		CASE WHEN t.deleted_at IS NOT NULL AND (e.status='claimed' OR (?1='student' AND e.status='returned')) THEN 'cancelled' ELSE e.status END,
		CASE WHEN ?1='delegate' AND e.status<>'submitted' THEN '' ELSE e.description END,COALESCE(e.requested_minutes,t.estimated_minutes),
		COALESCE(c.minutes,0),e.review_reason,
		CASE WHEN ?1='delegate' AND e.status<>'submitted' THEN '' ELSE
			COALESCE((SELECT GROUP_CONCAT(p.id) FROM school_proof p WHERE p.enrollment_id=e.id),'') END,
		e.review_revision,(?1<>'student' AND e.status IN ('approved','returned') AND (?1='admin' OR e.id NOT IN (`+archivedRecords+`))),
		(?1='student' AND e.status='approved' AND e.signature_required=1 AND e.signature IS NULL),COALESCE(e.check_in,''),COALESCE(e.check_out,''),
		COALESCE((SELECT p.name FROM school_task_position p WHERE p.id=e.position_id),'')
		FROM school_enrollment e JOIN school_task t ON e.task_id=t.id JOIN user u ON e.student_id=u.id
		LEFT JOIN school_credit c ON c.enrollment_id=e.id
		WHERE ((?1='student' AND e.student_id=?2) OR (?1='teacher' AND t.teacher_id=?2) OR ?1='admin'
			OR (?1='delegate' AND t.reviewer_student_id=?2 AND e.entered_by IS NULL AND e.student_id<>?2 AND e.status IN ('submitted','approved','returned'))) AND (?1 NOT IN ('teacher','delegate') OR e.status<>'submitted' OR e.id NOT IN (`+archivedRecords+`))
		ORDER BY e.id DESC`, scope, who.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []school.Enrollment
	for rows.Next() {
		var e school.Enrollment
		var proofs string
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Title, &e.StudentName, &e.Status, &e.Description, &e.EstimatedMinutes, &e.AwardedMinutes,
			&e.Reason, &proofs, &e.ReviewRevision, &e.CanRevokeReview, &e.NeedsSignature, &e.CheckIn, &e.CheckOut, &e.Position); err != nil {
			return nil, err
		}
		if proofs != "" {
			e.ProofIDs = strings.Split(proofs, ",")
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

// Registrations returns pending student registration requests for school staff.
func (s *Store) Registrations(ctx context.Context, who school.Actor) ([]school.Registration, error) {
	if who.Role != "admin" && who.Role != "teacher" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,username,name,class_name,COALESCE(volunteer_number,'') FROM school_registration WHERE state='pending' ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []school.Registration
	for rows.Next() {
		var r school.Registration
		if err := rows.Scan(&r.ID, &r.Username, &r.Name, &r.ClassName, &r.VolunteerNumber); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// Proof resolves metadata for the author, task teacher, administrator, or assigned reviewer.
func (s *Store) Proof(ctx context.Context, who school.Actor, id string) (school.Proof, error) {
	p := school.Proof{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT p.mime,p.size FROM school_proof p JOIN school_enrollment e ON p.enrollment_id=e.id
		JOIN school_task t ON e.task_id=t.id WHERE p.id=? AND
		(?='admin' OR (?='teacher' AND t.teacher_id=?) OR
			(?='student' AND (e.student_id=? OR (t.reviewer_student_id=? AND e.status='submitted'))))`,
		id, who.Role, who.Role, who.ID, who.Role, who.ID, who.ID).Scan(&p.MIME, &p.Size)
	if errors.Is(err, sql.ErrNoRows) {
		err = school.ErrForbidden
	}
	return p, err
}

// HasProof checks whether a managed file is referenced.
func (s *Store) HasProof(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_proof WHERE id=?)", id).Scan(&exists)
	return exists, err
}

// Image reads a small image and its MIME type.
func (s *Store) Image(ctx context.Context, kind string, owner int32) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT mime,contents FROM school_image WHERE kind=? AND owner_id=?", kind, owner).Scan(&mime, &data)
	return mime, data, err
}
