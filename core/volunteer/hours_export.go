// Package volunteer implements school rules independently of the database driver.
package volunteer

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	school "github.com/usememos/memos/store/volunteer"
)

// ExportRequest accepts a month, a task, or inclusive custom dates.
type ExportRequest struct {
	StartDate, EndDate, Month, ProofBy string
	TaskID                             int32
}

// CreateHoursExport validates the export scope and builds the snapshot while the repository reserves the credits.
func CreateHoursExport(ctx context.Context, repository school.HoursExportRepository, who school.Actor, request ExportRequest) (school.HoursExport, error) {
	if who.Role != "teacher" && who.Role != "admin" {
		return school.HoursExport{}, school.ErrForbidden
	}
	beijing := time.FixedZone("Asia/Shanghai", 8*60*60)
	scope, err := parseScope(request, beijing)
	if err != nil {
		return school.HoursExport{}, err
	}
	proofBy := strings.TrimSpace(request.ProofBy)
	if proofBy == "" {
		proofBy = "李伯威"
	}
	if utf8.RuneCountInString(proofBy) > 80 {
		return school.HoursExport{}, school.InvalidInput("证明人最多填写 80 个字符")
	}
	return repository.CreateHoursExport(ctx, who, scope, proofBy, func(credits []school.ExportCredit) (school.HoursExport, []school.HoursExportRow, error) {
		return summarizeCredits(credits, scope, beijing)
	})
}

func parseScope(request ExportRequest, location *time.Location) (school.HoursExportScope, error) {
	scope := school.HoursExportScope{Month: request.Month, TaskID: request.TaskID}
	custom := request.StartDate != "" || request.EndDate != ""
	if request.TaskID < 0 || (request.TaskID != 0 && (custom || request.Month != "")) || (request.Month != "" && custom) {
		return scope, school.InvalidInput("请选择一种导出范围")
	}
	if request.TaskID != 0 {
		return scope, nil
	}
	if request.Month != "" {
		month, err := time.ParseInLocation("2006-01", request.Month, location)
		if err != nil || month.Year() < 1900 || month.Year() >= 9999 {
			return scope, school.InvalidInput("请选择有效的活动月份")
		}
		scope.Start, scope.End = month, month.AddDate(0, 1, 0)
		return scope, nil
	}
	start, startErr := time.ParseInLocation(time.DateOnly, request.StartDate, location)
	end, endErr := time.ParseInLocation(time.DateOnly, request.EndDate, location)
	if startErr != nil || endErr != nil || end.Before(start) || start.Year() < 1900 || end.Year() >= 9999 {
		return scope, school.InvalidInput("请选择有效的活动日期范围")
	}
	scope.Start, scope.End = start, end.AddDate(0, 0, 1)
	return scope, nil
}

func summarizeCredits(credits []school.ExportCredit, scope school.HoursExportScope, location *time.Location) (school.HoursExport, []school.HoursExportRow, error) {
	var batch school.HoursExport
	if len(credits) == 0 {
		return batch, nil, school.InvalidInput("所选范围没有可导出的已批准工时")
	}
	batch.Month, batch.TaskID = scope.Month, scope.TaskID
	if scope.TaskID == 0 {
		batch.StartDate = scope.Start.Format(time.DateOnly)
		batch.EndDate = scope.End.AddDate(0, 0, -1).Format(time.DateOnly)
	}
	var rows []school.HoursExportRow
	students := make(map[int32]bool)
	for _, credit := range credits {
		if credit.Number == "" {
			return batch, nil, school.InvalidInput("学生「" + credit.Name + "」还未绑定义工号，请先补填再导出")
		}
		startsAt, err := time.Parse(time.RFC3339, credit.StartsAt)
		if err != nil {
			return batch, nil, err
		}
		date := startsAt.In(location)
		if scope.TaskID != 0 && batch.StartDate == "" {
			batch.TaskTitle = credit.Project
			batch.StartDate = date.Format(time.DateOnly)
			batch.EndDate = batch.StartDate
		}
		formatTime := func(value string, checkout bool) (string, error) {
			if value == "" {
				return "", nil
			}
			stamp, err := time.Parse(time.RFC3339, value)
			if err != nil {
				return "", err
			}
			formatted := stamp.In(location).Format("15:04")
			if checkout && stamp.In(location).Format(time.DateOnly) != date.Format(time.DateOnly) {
				formatted += "（次日）"
			}
			return formatted, nil
		}
		checkIn, err := formatTime(credit.CheckIn, false)
		if err != nil {
			return batch, nil, err
		}
		checkOut, err := formatTime(credit.CheckOut, true)
		if err != nil {
			return batch, nil, err
		}
		hours := school.HourTenths(credit.Minutes)
		rows = append(rows, school.HoursExportRow{
			Number: credit.Number, Name: credit.Name, Project: credit.Project, ServiceDate: date.Format("2006/01/02"),
			CheckIn: checkIn, CheckOut: checkOut, TaskID: credit.TaskID, StudentID: credit.StudentID,
			Description: credit.Description, Location: credit.Location, Phone: credit.Phone, StartsAt: credit.StartsAt,
			CheckInAt: credit.CheckIn, CheckOutAt: credit.CheckOut, HourTenths: hours, Signature: credit.Signature,
		})
		students[credit.StudentID] = true
		batch.HourTenths += hours
	}
	batch.StudentCount = int32(len(students))
	return batch, rows, nil
}
