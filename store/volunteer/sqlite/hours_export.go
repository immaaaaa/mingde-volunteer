package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// Imported positions may carry a time suffix to distinguish shifts within one task.
const exportProject = `CASE WHEN pos.id IS NULL THEN t.title
	WHEN imported.enrollment_id IS NOT NULL THEN imported.project
	ELSE t.title || '-' || pos.name END`

// Only active, confirmed batches lock edits. Restoring one of several batches must not unlock the others.
const archivedRecords = `SELECT i.enrollment_id FROM school_hours_export_item i
	JOIN school_hours_export b ON b.id=i.export_id WHERE i.active=1 AND b.state='archived'`

const archivedTasks = `SELECT task_id FROM school_enrollment WHERE id IN (` + archivedRecords + `)`

func checkRecordEdit(ctx context.Context, tx *sql.Tx, who school.Actor, id int32) error {
	if who.Role == "admin" {
		return nil
	}
	var locked bool
	if err := tx.QueryRowContext(ctx, `SELECT ? IN (`+archivedRecords+`)`, id).Scan(&locked); err != nil {
		return err
	}
	if locked {
		return school.ErrForbidden
	}
	return nil
}

const hoursExportColumns = "id,start_date,end_date,proof_by,entered_by,created_at,record_count,student_count,hour_tenths,state,changed_at,COALESCE(task_id,0),task_title,month,invalidated_at"

func hoursExportFields(b *school.HoursExport) []any {
	return []any{&b.ID, &b.StartDate, &b.EndDate, &b.ProofBy, &b.EnteredBy, &b.CreatedAt, &b.RecordCount,
		&b.StudentCount, &b.HourTenths, &b.State, &b.ChangedAt, &b.TaskID, &b.TaskTitle, &b.Month, &b.InvalidatedAt}
}

func canExportHours(who school.Actor) bool { return who.Role == "teacher" || who.Role == "admin" }

// CreateHoursExport saves a frozen summary and reserves its credits atomically.
func (s *Store) CreateHoursExport(ctx context.Context, who school.Actor, scope school.HoursExportScope, proofBy string, summarize school.SummarizeCredits) (school.HoursExport, error) {
	var batch school.HoursExport
	if !canExportHours(who) {
		return batch, school.ErrForbidden
	}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		credits, err := exportableHours(ctx, tx, scope)
		if err != nil {
			return err
		}
		snapshot, exportRows, err := summarize(credits)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(exportRows)
		if err != nil {
			return err
		}
		students := make(map[int32]bool)
		for _, credit := range credits {
			students[credit.StudentID] = true
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO school_hours_export
			(start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json,task_id,task_title,month)
			VALUES (?,?,?,?,?,?,?,?,?,?,NULLIF(?,0),?,?) RETURNING `+hoursExportColumns,
			snapshot.StartDate, snapshot.EndDate, proofBy, who.Name, who.ID, now(), len(credits), len(students), snapshot.HourTenths,
			string(payload), scope.TaskID, snapshot.TaskTitle, scope.Month).Scan(hoursExportFields(&batch)...); err != nil {
			return err
		}
		statement, err := tx.PrepareContext(ctx, "INSERT INTO school_hours_export_item(export_id,enrollment_id) VALUES (?,?)")
		if err != nil {
			return err
		}
		defer statement.Close()
		for _, credit := range credits {
			if _, err := statement.ExecContext(ctx, batch.ID, credit.EnrollmentID); err != nil {
				return err
			}
		}
		return nil
	})
	return batch, err
}

func exportableHours(ctx context.Context, tx *sql.Tx, scope school.HoursExportScope) ([]school.ExportCredit, error) {
	where := "CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END>=? AND CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END<?"
	args := []any{scope.Start.UTC().Format(time.RFC3339), scope.End.UTC().Format(time.RFC3339)}
	if scope.TaskID != 0 {
		where = "t.id=?"
		args = []any{scope.TaskID}
	}
	if scope.Month == "" {
		where += ` AND imported.enrollment_id IS NULL
			AND NOT EXISTS (SELECT 1 FROM school_hours_export_item i WHERE i.enrollment_id=e.id AND i.active=1)`
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.id,e.student_id,t.id,COALESCE(NULLIF(u.nickname,''),u.username),
		COALESCE(d.volunteer_number,p.volunteer_number,''),CASE WHEN d.user_id IS NOT NULL THEN d.username WHEN h.user_id IS NOT NULL THEN COALESCE(h.student_number,'') ELSE u.username END,
		`+exportProject+` AS export_project,t.description,t.location,COALESCE(p.phone,''),CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END,c.minutes,t.estimated_minutes,COALESCE(e.check_in,''),COALESCE(e.check_out,''),e.signature,CASE WHEN t.publisher_role='admin' THEN '李伯威' ELSE COALESCE(NULLIF(publisher.nickname,''),publisher.username) END
		FROM school_credit c JOIN school_enrollment e ON e.id=c.enrollment_id
		JOIN school_task t ON t.id=e.task_id JOIN user publisher ON publisher.id=t.teacher_id JOIN user u ON u.id=e.student_id
		LEFT JOIN school_profile p ON p.user_id=e.student_id
 LEFT JOIN school_deleted_account d ON d.user_id=e.student_id
		LEFT JOIN school_historical_student h ON h.user_id=e.student_id
		LEFT JOIN school_task_position pos ON pos.id=e.position_id
		LEFT JOIN school_import_record imported ON imported.enrollment_id=e.id
		WHERE e.status='approved' AND `+where+`
		ORDER BY t.id,export_project,CASE WHEN e.repeat_entry=1 THEN e.check_in ELSE t.starts_at END,p.volunteer_number,u.id,e.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var credits []school.ExportCredit
	for rows.Next() {
		var credit school.ExportCredit
		var estimated int32
		if err := rows.Scan(&credit.EnrollmentID, &credit.StudentID, &credit.TaskID, &credit.Name, &credit.Number, &credit.StudentNumber, &credit.Project, &credit.Description, &credit.Location, &credit.Phone, &credit.StartsAt, &credit.Minutes, &estimated, &credit.CheckIn, &credit.CheckOut, &credit.Signature, &credit.ProofBy); err != nil {
			return nil, err
		}
		if credit.CheckIn == "" {
			start, err := time.Parse(time.RFC3339, credit.StartsAt)
			if err != nil {
				return nil, err
			}
			credit.CheckIn = start.Format(time.RFC3339)
			credit.CheckOut = start.Add(time.Duration(credit.Minutes) * time.Minute).Format(time.RFC3339)
		}
		credits = append(credits, credit)
	}
	return credits, rows.Err()
}

// ListHoursExports returns export history for school staff.
func (s *Store) ListHoursExports(ctx context.Context, who school.Actor) ([]school.HoursExport, error) {
	if !canExportHours(who) {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+hoursExportColumns+" FROM school_hours_export ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batches []school.HoursExport
	for rows.Next() {
		var batch school.HoursExport
		if err := rows.Scan(hoursExportFields(&batch)...); err != nil {
			return nil, err
		}
		batches = append(batches, batch)
	}
	return batches, rows.Err()
}

// HoursExportDownload returns the saved rows so a re-download uses the original export values.
func (s *Store) HoursExportDownload(ctx context.Context, who school.Actor, id int32) (school.HoursExport, []school.HoursExportRow, error) {
	var batch school.HoursExport
	if !canExportHours(who) {
		return batch, nil, school.ErrForbidden
	}
	var payload string
	err := s.db.QueryRowContext(ctx, "SELECT "+hoursExportColumns+",rows_json FROM school_hours_export WHERE id=?", id).
		Scan(append(hoursExportFields(&batch), &payload)...)
	if errors.Is(err, sql.ErrNoRows) {
		return batch, nil, school.InvalidInput("找不到该导出批次")
	}
	if err != nil {
		return batch, nil, err
	}
	if batch.State == "restored" && batch.InvalidatedAt != "" {
		return batch, nil, school.InvalidInput("该批次的工时已变更，请重新导出")
	}
	var rows []school.HoursExportRow
	err = json.Unmarshal([]byte(payload), &rows)
	return batch, rows, err
}

// ArchiveHoursExport confirms that a pending batch was imported by staff.
func (s *Store) ArchiveHoursExport(ctx context.Context, who school.Actor, id int32) error {
	if !canExportHours(who) {
		return school.ErrForbidden
	}
	result, err := s.db.ExecContext(ctx, "UPDATE school_hours_export SET state='archived',changed_at=? WHERE id=? AND state='pending'", now(), id)
	return changed(result, err)
}

// RestoreHoursExport releases the records for re-export and retains the batch history.
func (s *Store) RestoreHoursExport(ctx context.Context, who school.Actor, id int32) error {
	if !canExportHours(who) {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var state, changedAt string
		err := tx.QueryRowContext(ctx, "SELECT state,changed_at FROM school_hours_export WHERE id=?", id).Scan(&state, &changedAt)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && state != "pending" && state != "archived") {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		current := time.Now().UTC()
		if state == "archived" {
			if who.Role != "admin" {
				return school.ErrForbidden
			}
			deadline, err := school.HoursArchiveDeadline(changedAt)
			if err != nil {
				return err
			}
			if !current.Before(deadline) {
				return school.InvalidInput("该批次已超过 7 天恢复期限")
			}
		}
		if _, err = tx.ExecContext(ctx, "UPDATE school_hours_export SET state='restored',changed_at=? WHERE id=?", current.Format(time.RFC3339), id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE school_hours_export_item SET active=0 WHERE export_id=?", id)
		return err
	})
}
