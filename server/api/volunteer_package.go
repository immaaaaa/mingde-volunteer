package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) downloadHoursPackage(w http.ResponseWriter, r *http.Request) {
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
	batch, rows, err := s.store.HoursExportDownload(r.Context(), actor, int32(id))
	if err != nil {
		httpFailure(w, err)
		return
	}
	month, err := time.ParseInLocation("2006-01", batch.Month, time.FixedZone("Asia/Shanghai", 8*3600))
	if err != nil {
		httpFailure(w, school.InvalidInput("仅按月生成的批次可以下载三份文件"))
		return
	}
	entries := make([]school.MonthlyAttendanceEntry, 0, len(rows))
	missing := 0
	for _, row := range rows {
		if row.TaskID == 0 || row.StudentID == 0 || row.StartsAt == "" {
			httpFailure(w, school.InvalidInput("旧批次未保存签到表所需信息，请重新生成批次"))
			return
		}
		entry := school.MonthlyAttendanceEntry{TaskID: row.TaskID, StudentID: row.StudentID, Title: row.Project, Description: row.Description,
			Location: row.Location, StartsAt: row.StartsAt, Number: row.Number, Name: row.Name, Phone: row.Phone, StudentNumber: row.StudentNumber,
			CheckIn: row.CheckInAt, CheckOut: row.CheckOutAt, Minutes: row.Minutes, Signature: row.Signature}
		// Frozen batches from before minute precision stored only tenths.
		if entry.Minutes == 0 {
			entry.Minutes = row.HourTenths * 6
		}
		if len(entry.Signature) == 0 || entry.CheckIn == "" || entry.CheckOut == "" || entry.Phone == "" || entry.Number == "" || entry.StudentNumber == "" {
			missing++
		}
		entries = append(entries, entry)
	}
	if r.URL.Query().Get("preview") == "1" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]int{"count": len(entries), "missing": missing})
		return
	}
	hours, err := hoursWorkbook(batch, rows)
	if err != nil {
		httpFailure(w, err)
		return
	}
	attendance, err := monthlyAttendanceWorkbook(month, entries)
	if err != nil {
		httpFailure(w, err)
		return
	}
	application, err := applicationDocument(month, entries)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if kind := r.URL.Query().Get("file"); kind != "" && kind != "package" {
		files := map[string]struct {
			name, media string
			data        []byte
		}{
			"hours":       {"义工时统计表.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", hours},
			"attendance":  {"月度签到表.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", attendance},
			"application": {"活动申请表.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", application},
		}
		file, ok := files[kind]
		if !ok {
			httpFailure(w, school.ErrInvalid)
			return
		}
		w.Header().Set("Content-Type", file.media)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.name}))
		_, _ = w.Write(file.data)
		return
	}
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for _, file := range []struct {
		name string
		data []byte
	}{
		{"义工时统计表.xlsx", hours}, {"义工服务签到表.xlsx", attendance}, {"义工时活动申请表.docx", application},
	} {
		out, err := archive.Create(file.name)
		if err != nil {
			httpFailure(w, err)
			return
		}
		if _, err := out.Write(file.data); err != nil {
			httpFailure(w, err)
			return
		}
	}
	if err := archive.Close(); err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fmt.Sprintf("义工时材料_%s_批次%d.zip", batch.Month, batch.ID)}))
	w.Header().Set("Content-Length", strconv.Itoa(data.Len()))
	_, _ = w.Write(data.Bytes())
}
