package volunteer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// HoursExport is a dated export batch and its import confirmation state.
type HoursExport struct {
	ID, RecordCount, StudentCount, HourTenths                           int32
	StartDate, EndDate, ProofBy, EnteredBy, CreatedAt, State, ChangedAt string
}

// HoursExportRow is the frozen interval total for one student.
type HoursExportRow struct {
	Number, Name, Project, ServiceDate string
	HourTenths                         int32
}

const hoursExportColumns = "id,start_date,end_date,proof_by,entered_by,created_at,record_count,student_count,hour_tenths,state,changed_at"

func (b *HoursExport) scanFields() []any {
	return []any{&b.ID, &b.StartDate, &b.EndDate, &b.ProofBy, &b.EnteredBy, &b.CreatedAt, &b.RecordCount,
		&b.StudentCount, &b.HourTenths, &b.State, &b.ChangedAt}
}

func canExportHours(who Actor) bool { return who.Role == "teacher" || who.Role == "admin" }

// CreateHoursExport reserves the exact credits included and stores their spreadsheet rows in one transaction.
func (s *Store) CreateHoursExport(ctx context.Context, who Actor, startDate, endDate, proofBy string) (HoursExport, error) {
	var batch HoursExport
	if !canExportHours(who) {
		return batch, ErrForbidden
	}
	beijing := time.FixedZone("Asia/Shanghai", 8*60*60)
	start, startErr := time.ParseInLocation(time.DateOnly, startDate, beijing)
	end, endErr := time.ParseInLocation(time.DateOnly, endDate, beijing)
	if startErr != nil || endErr != nil || end.Before(start) || start.Year() < 1900 || end.Year() >= 9999 {
		return batch, invalidInput("请选择有效的活动日期范围")
	}
	proofBy = strings.TrimSpace(proofBy)
	if proofBy == "" {
		proofBy = "李伯威"
	}
	if utf8.RuneCountInString(proofBy) > 80 {
		return batch, invalidInput("证明人最多填写 80 个字符")
	}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		ids, exportRows, err := exportableHours(ctx, tx, start, end.AddDate(0, 0, 1))
		if err != nil {
			return err
		}
		payload, err := json.Marshal(exportRows)
		if err != nil {
			return err
		}
		var total int32
		for _, row := range exportRows {
			total += row.HourTenths
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO school_hours_export
			(start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json)
			VALUES (?,?,?,?,?,?,?,?,?,?) RETURNING `+hoursExportColumns,
			startDate, endDate, proofBy, who.Name, who.ID, now(), len(ids), len(exportRows), total, string(payload)).Scan(batch.scanFields()...); err != nil {
			return err
		}
		statement, err := tx.PrepareContext(ctx, "INSERT INTO school_hours_export_item(export_id,enrollment_id) VALUES (?,?)")
		if err != nil {
			return err
		}
		defer statement.Close()
		for _, id := range ids {
			if _, err := statement.ExecContext(ctx, batch.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
	return batch, err
}

func exportableHours(ctx context.Context, tx *sql.Tx, start, end time.Time) ([]int32, []HoursExportRow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT e.id,e.student_id,COALESCE(NULLIF(u.nickname,''),u.username),
		COALESCE(p.volunteer_number,''),t.title,t.starts_at,c.minutes
		FROM school_credit c JOIN school_enrollment e ON e.id=c.enrollment_id
		JOIN school_task t ON t.id=e.task_id JOIN user u ON u.id=e.student_id
		LEFT JOIN school_profile p ON p.user_id=e.student_id
		WHERE e.status='approved' AND t.starts_at>=? AND t.starts_at<? AND NOT EXISTS
			(SELECT 1 FROM school_hours_export_item i WHERE i.enrollment_id=e.id AND i.active=1)
		ORDER BY p.volunteer_number,u.id,t.starts_at,e.id`, start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ids []int32
	var result []HoursExportRow
	var previousStudent int32
	for rows.Next() {
		var id, studentID, minutes int32
		var name, number, project, startsAt string
		if err := rows.Scan(&id, &studentID, &name, &number, &project, &startsAt, &minutes); err != nil {
			return nil, nil, err
		}
		if number == "" {
			return nil, nil, invalidInput("学生「" + name + "」还未绑定义工号，请先补填再导出")
		}
		activityTime, err := time.Parse(time.RFC3339, startsAt)
		if err != nil {
			return nil, nil, err
		}
		date := activityTime.In(start.Location()).Format("2006/01/02")
		if len(result) == 0 || previousStudent != studentID {
			result = append(result, HoursExportRow{Number: number, Name: name, Project: project, ServiceDate: date})
			previousStudent = studentID
		}
		row := &result[len(result)-1]
		if row.Project != project {
			row.Project = "校园志愿服务汇总"
		}
		if row.ServiceDate != date {
			row.ServiceDate = ""
		}
		row.HourTenths += HourTenths(minutes)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(ids) == 0 {
		return nil, nil, invalidInput("该日期范围没有可导出的已批准工时")
	}
	return ids, result, nil
}

// ListHoursExports returns export history for school staff.
func (s *Store) ListHoursExports(ctx context.Context, who Actor) ([]HoursExport, error) {
	if !canExportHours(who) {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+hoursExportColumns+" FROM school_hours_export ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batches []HoursExport
	for rows.Next() {
		var batch HoursExport
		if err := rows.Scan(batch.scanFields()...); err != nil {
			return nil, err
		}
		batches = append(batches, batch)
	}
	return batches, rows.Err()
}

// HoursExportDownload returns the saved rows so a re-download uses the original export values.
func (s *Store) HoursExportDownload(ctx context.Context, who Actor, id int32) (HoursExport, []HoursExportRow, error) {
	var batch HoursExport
	if !canExportHours(who) {
		return batch, nil, ErrForbidden
	}
	var payload string
	err := s.db.QueryRowContext(ctx, "SELECT "+hoursExportColumns+",rows_json FROM school_hours_export WHERE id=?", id).
		Scan(append(batch.scanFields(), &payload)...)
	if errors.Is(err, sql.ErrNoRows) {
		return batch, nil, invalidInput("找不到该导出批次")
	}
	if err != nil {
		return batch, nil, err
	}
	var rows []HoursExportRow
	err = json.Unmarshal([]byte(payload), &rows)
	return batch, rows, err
}

// ArchiveHoursExport confirms that a pending batch was imported by staff.
func (s *Store) ArchiveHoursExport(ctx context.Context, who Actor, id int32) error {
	if !canExportHours(who) {
		return ErrForbidden
	}
	result, err := s.db.ExecContext(ctx, "UPDATE school_hours_export SET state='archived',changed_at=? WHERE id=? AND state='pending'", now(), id)
	return changed(result, err)
}

// RestoreHoursExport releases the records for re-export and retains the batch history.
func (s *Store) RestoreHoursExport(ctx context.Context, who Actor, id int32) error {
	if !canExportHours(who) {
		return ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE school_hours_export SET state='restored',changed_at=? WHERE id=? AND state IN ('pending','archived')", now(), id)
		if err := changed(result, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE school_hours_export_item SET active=0 WHERE export_id=?", id)
		return err
	})
}
