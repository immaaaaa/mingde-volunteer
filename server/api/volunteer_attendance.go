package api

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

// These are the presentation parts of the sign-in template. The workbook's
// sample entries and metadata are excluded.
//
//go:embed volunteer_template/attendance_styles.xml
var attendanceStyles string

//go:embed volunteer_template/attendance_theme.xml
var attendanceTheme string

func (s *volunteerService) cancelClaim(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.CancelClaim(r.Context(), actor, int32(id)); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) activityDates(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	dates, err := s.store.ActivityDates(r.Context(), actor)
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(dates)
}

func (s *volunteerService) setAttendance(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if r.Method == http.MethodGet {
		in, out, err := s.store.EnrollmentTimes(r.Context(), actor, int32(id))
		if err != nil {
			httpFailure(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"checkIn": in, "checkOut": out})
		return
	}
	var request struct {
		CheckIn  string `json:"checkIn"`
		CheckOut string `json:"checkOut"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.SetAttendance(r.Context(), actor, int32(id), request.CheckIn, request.CheckOut); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) setAttendanceBatch(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	var request struct {
		EnrollmentIDs []int32 `json:"enrollmentIds"`
		CheckIn       string  `json:"checkIn"`
		CheckOut      string  `json:"checkOut"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.SetAttendanceBatch(r.Context(), actor, request.EnrollmentIDs, request.CheckIn, request.CheckOut); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) downloadAttendance(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	task, entries, err := s.store.TaskAttendance(r.Context(), actor, int32(id))
	if err != nil {
		httpFailure(w, err)
		return
	}
	startsAt, err := time.Parse(time.RFC3339, task.StartsAt)
	if err != nil {
		httpFailure(w, err)
		return
	}
	date := startsAt.In(time.FixedZone("Asia/Shanghai", 8*60*60))
	data, err := singleSheetWorkbook("签到表", attendanceStyles, attendanceTheme, attendanceWorksheet(task.Title, date, entries))
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeWorkbookDownload(w, fmt.Sprintf("签到表_%s_%d.xlsx", date.Format("2006-01-02"), id), data)
}

func attendanceWorksheet(title string, date time.Time, entries []school.AttendanceEntry) string {
	var sheet strings.Builder
	lastRow := 3 + max(11, len(entries))
	fmt.Fprintf(&sheet, `<worksheet xmlns="%s"><dimension ref="A1:H%d"/><sheetFormatPr defaultRowHeight="13.5"/><cols>`, workbookSheetNS, lastRow)
	for i, width := range [...]string{"15", "11", "18", "14", "11.5", "11.5", "14", "26"} {
		fmt.Fprintf(&sheet, `<col min="%d" max="%d" width="%s" customWidth="1"/>`, i+1, i+1, width)
	}
	sheet.WriteString(`</cols><sheetData><row r="1" ht="38.1" customHeight="1">`)
	writeHoursCell(&sheet, 1, 0, 10, fmt.Sprintf("明德书院义工服务签到表（%d年%d月）", date.Year(), date.Month()))
	for column := 1; column < 8; column++ {
		writeHoursCell(&sheet, 1, column, 11, "")
	}
	sheet.WriteString(`</row><row r="2" ht="32.1" customHeight="1">`)
	for column, header := range [...]string{"义工号", "姓名", "学号", "日期", "开始时间", "结束时间", "时长（小时）", "备注"} {
		writeHoursCell(&sheet, 2, column, 1, header)
	}
	sheet.WriteString(`</row><row r="3" ht="24" customHeight="1">`)
	var total int64
	for _, entry := range entries {
		total += int64(school.HourTenths(entry.ApprovedMinutes))
	}
	writeHoursCell(&sheet, 3, 0, 12, fmt.Sprintf("%s  ·  %s  ·  报名 %d 人  ·  已批 %d.%d 小时",
		title, date.Format("2006/01/02"), len(entries), total/10, total%10))
	for column := 1; column < 8; column++ {
		writeHoursCell(&sheet, 3, column, 13, "")
	}
	sheet.WriteString(`</row>`)
	// Excel's modern date serials count days from 1899-12-30. Use the
	// activity's calendar date in Beijing, independent of the server zone.
	midnight := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	serial := midnight.Unix()/86400 + 25569
	for row := 4; row <= lastRow; row++ {
		var entry school.AttendanceEntry
		enrolled := row-4 < len(entries)
		if enrolled {
			entry = entries[row-4]
		}
		fmt.Fprintf(&sheet, `<row r="%d" ht="21" customHeight="1">`, row)
		writeHoursCell(&sheet, row, 0, 2, entry.Number)
		writeHoursCell(&sheet, row, 1, 2, entry.Name)
		writeHoursCell(&sheet, row, 2, 2, entry.StudentNumber)
		if enrolled {
			fmt.Fprintf(&sheet, `<c r="D%d" s="3"><v>%d</v></c>`, row, serial)
		} else {
			writeHoursCell(&sheet, row, 3, 3, "")
		}
		writeHoursCell(&sheet, row, 4, 4, "")
		writeHoursCell(&sheet, row, 5, 4, "")
		if entry.ApprovedMinutes > 0 {
			hours := school.HourTenths(entry.ApprovedMinutes)
			fmt.Fprintf(&sheet, `<c r="G%d" s="5"><v>%d.%d</v></c>`, row, hours/10, hours%10)
		} else {
			writeHoursCell(&sheet, row, 6, 5, "")
		}
		remarksStyle := 17
		if row == 4 {
			remarksStyle = 7
		} else if row == lastRow {
			remarksStyle = 18
		}
		writeHoursCell(&sheet, row, 7, remarksStyle, "")
		sheet.WriteString(`</row>`)
	}
	fmt.Fprintf(&sheet, `</sheetData><mergeCells count="3"><mergeCell ref="A1:H1"/><mergeCell ref="A3:H3"/><mergeCell ref="H4:H%d"/></mergeCells>`, lastRow)
	sheet.WriteString(`<pageMargins left="0.55" right="0.55" top="0.7" bottom="0.7" header="0.5" footer="0.5"/><pageSetup paperSize="9" orientation="portrait"/></worksheet>`)
	return sheet.String()
}
