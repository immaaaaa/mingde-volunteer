package volunteer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Task is a published activity with its enrollment period and capacity.
type Task struct {
	Coordinates                                                   *TaskCoordinates
	Attachments                                                   []TaskAttachment
	ReviewerStudentID                                             int32
	ReviewerName                                                  string
	ID, Capacity, EstimatedMinutes, Claimed                       int32
	Title, Description, Location, StartsAt, Deadline, TeacherName string
	CanClaim                                                      bool
}

// Enrollment is the student's progress and any approved hours.
type Enrollment struct {
	ID, TaskID, EstimatedMinutes, AwardedMinutes    int32
	Title, StudentName, Status, Description, Reason string
	ProofIDs                                        []string
}

// Proof holds the stable key and metadata of a disk-backed image.
type Proof struct {
	ID, MIME string
	Size     int
}

const minutesPerTenthHour = 6

// HourTenths converts stored minutes to the 0.1-hour reporting unit.
func HourTenths(minutes int32) int32 {
	return (minutes + minutesPerTenthHour/2) / minutesPerTenthHour
}

func validHourMinutes(minutes int32) bool {
	return minutes >= minutesPerTenthHour && minutes <= 1440 && minutes%minutesPerTenthHour == 0
}

const invalidHours = invalidInput("请输入 0.1 至 24 小时的工时，以 0.1 小时递增")

// Claim inserts one enrollment while holding the SQLite write transaction.
func (s *Store) Claim(ctx context.Context, who Actor, taskID int32) error {
	if who.Role != "student" {
		return ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO school_enrollment(task_id,student_id)
			SELECT t.id, ? FROM school_task t WHERE t.id=? AND t.deleted_at IS NULL AND t.deadline>?
			AND (SELECT COUNT(*) FROM school_enrollment e WHERE e.task_id=t.id) < t.capacity
			ON CONFLICT(task_id,student_id) DO NOTHING`, who.ID, taskID, now())
		return changed(result, err)
	})
}

// Submit records proof metadata and moves an enrollment into review.
func (s *Store) Submit(ctx context.Context, who Actor, id int32, description string, proofs []Proof) ([]string, error) {
	if who.Role != "student" {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(description) == "" || len(description) > 10000 {
		return nil, ErrInvalid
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
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				rows.Close()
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
func (s *Store) Review(ctx context.Context, who Actor, id int32, approve bool, minutes int32, reason string) error {
	if who.Role != "teacher" && who.Role != "admin" && who.Role != "student" {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 2000 {
		return ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var owner, estimate, delegate, student int32
		var status string
		err := tx.QueryRowContext(ctx, `SELECT t.teacher_id,t.estimated_minutes,e.status,COALESCE(t.reviewer_student_id,0),e.student_id
			FROM school_enrollment e JOIN school_task t ON e.task_id=t.id WHERE e.id=?`, id).Scan(&owner, &estimate, &status, &delegate, &student)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		if who.Role != "admin" && !(who.Role == "teacher" && who.ID == owner) &&
			!(who.Role == "student" && who.ID == delegate && who.ID != student) {
			return ErrForbidden
		}
		if status != "submitted" {
			return ErrConflict
		}
		state := "returned"
		if approve {
			defaultMinutes := max(1, HourTenths(estimate)) * minutesPerTenthHour
			if minutes == 0 {
				minutes = defaultMinutes
			}
			if !validHourMinutes(minutes) {
				return invalidHours
			}
			if minutes != defaultMinutes && reason == "" {
				return invalidInput("调整工时需要填写原因")
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_credit VALUES (?,?)", id, minutes); err != nil {
				return err
			}
			state = "approved"
		} else if reason == "" {
			return ErrInvalid
		}
		_, err = tx.ExecContext(ctx, `UPDATE school_enrollment SET status=?,review_reason=?,reviewed_by=?,reviewed_at=?
			WHERE id=?`, state, reason, who.ID, now(), id)
		return err
	})
}

// Tasks returns activities visible to the actor.
func (s *Store) Tasks(ctx context.Context, who Actor) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.title,t.description,t.location,t.starts_at,t.deadline,t.capacity,t.estimated_minutes,
		COUNT(e.id),u.nickname, ?='student' AND t.deadline>? AND COUNT(e.id)<t.capacity AND
		NOT EXISTS(SELECT 1 FROM school_enrollment mine WHERE mine.task_id=t.id AND mine.student_id=?),
		COALESCE(t.reviewer_student_id,0),COALESCE(NULLIF(reviewer.nickname,''),reviewer.username,''),
		t.location_lat,t.location_lng,COALESCE((SELECT json_group_array(json_object('id',a.id,'name',a.name,'mime',a.mime,'size',a.size))
			FROM school_task_attachment a WHERE a.task_id=t.id),'[]')
		FROM school_task t JOIN user u ON u.id=t.teacher_id LEFT JOIN school_enrollment e ON e.task_id=t.id
		LEFT JOIN user reviewer ON reviewer.id=t.reviewer_student_id
		WHERE t.deleted_at IS NULL AND (?<>'teacher' OR t.teacher_id=?) GROUP BY t.id ORDER BY t.id DESC`, who.Role, now(), who.ID, who.Role, who.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Task
	for rows.Next() {
		var t Task
		var latitude, longitude sql.NullFloat64
		var attachments []byte
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Location, &t.StartsAt, &t.Deadline, &t.Capacity, &t.EstimatedMinutes,
			&t.Claimed, &t.TeacherName, &t.CanClaim, &t.ReviewerStudentID, &t.ReviewerName, &latitude, &longitude, &attachments); err != nil {
			return nil, err
		}
		if latitude.Valid && longitude.Valid {
			t.Coordinates = &TaskCoordinates{Latitude: latitude.Float64, Longitude: longitude.Float64}
		}
		if err := json.Unmarshal(attachments, &t.Attachments); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

// Enrollments returns the actor's regular enrollment view or its delegated review queue.
func (s *Store) Enrollments(ctx context.Context, who Actor, delegated bool) ([]Enrollment, error) {
	scope := who.Role
	if delegated {
		if who.Role != "student" {
			return nil, ErrForbidden
		}
		scope = "delegate"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,t.id,t.title,u.nickname,
		CASE WHEN t.deleted_at IS NOT NULL AND e.status IN ('claimed','returned') THEN 'cancelled' ELSE e.status END,e.description,t.estimated_minutes,
		COALESCE(c.minutes,0),e.review_reason,
		COALESCE((SELECT GROUP_CONCAT(p.id) FROM school_proof p WHERE p.enrollment_id=e.id),'')
		FROM school_enrollment e JOIN school_task t ON e.task_id=t.id JOIN user u ON e.student_id=u.id
		LEFT JOIN school_credit c ON c.enrollment_id=e.id
		WHERE (?='student' AND e.student_id=?) OR (?='teacher' AND t.teacher_id=?) OR ?='admin'
			OR (?='delegate' AND t.reviewer_student_id=? AND e.student_id<>? AND e.status='submitted')
		ORDER BY e.id DESC`, scope, who.ID, scope, who.ID, scope, scope, who.ID, who.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Enrollment
	for rows.Next() {
		var e Enrollment
		var proofs string
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Title, &e.StudentName, &e.Status, &e.Description, &e.EstimatedMinutes, &e.AwardedMinutes, &e.Reason, &proofs); err != nil {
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
func (s *Store) Registrations(ctx context.Context, who Actor) ([]Registration, error) {
	if who.Role != "admin" && who.Role != "teacher" {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id,username,name,class_name,COALESCE(volunteer_number,'') FROM school_registration WHERE state='pending' ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Registration
	for rows.Next() {
		var r Registration
		if err := rows.Scan(&r.ID, &r.Username, &r.Name, &r.ClassName, &r.VolunteerNumber); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// Proof resolves metadata for the author, task teacher, administrator, or assigned reviewer.
func (s *Store) Proof(ctx context.Context, who Actor, id string) (Proof, error) {
	p := Proof{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT p.mime,p.size FROM school_proof p JOIN school_enrollment e ON p.enrollment_id=e.id
		JOIN school_task t ON e.task_id=t.id WHERE p.id=? AND
		(?='admin' OR (?='teacher' AND t.teacher_id=?) OR
			(?='student' AND (e.student_id=? OR (t.reviewer_student_id=? AND e.status='submitted'))))`,
		id, who.Role, who.Role, who.ID, who.Role, who.ID, who.ID).Scan(&p.MIME, &p.Size)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrForbidden
	}
	return p, err
}

// HasProof checks whether a managed file is referenced.
func (s *Store) HasProof(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_proof WHERE id=?)", id).Scan(&exists)
	return exists, err
}

// PutImage saves a small image as a BLOB keyed by its purpose and owner.
func (s *Store) PutImage(ctx context.Context, kind string, owner int32, mime string, data []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_image VALUES (?,?,?,?) ON CONFLICT(kind,owner_id)
		DO UPDATE SET mime=excluded.mime, contents=excluded.contents`, kind, owner, mime, data)
	return err
}

// Image reads a small image and its MIME type.
func (s *Store) Image(ctx context.Context, kind string, owner int32) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT mime,contents FROM school_image WHERE kind=? AND owner_id=?", kind, owner).Scan(&mime, &data)
	return mime, data, err
}
