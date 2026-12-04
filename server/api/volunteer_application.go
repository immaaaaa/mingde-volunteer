package api

import (
	"bytes"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lukasjarosch/go-docx"

	school "github.com/usememos/memos/store/volunteer"
)

//go:embed volunteer_template/application.docx
var applicationTemplate []byte

// go-docx uses global run counters while parsing documents.
var applicationDocumentMu sync.Mutex

func applicationDocument(month time.Time, entries []school.MonthlyAttendanceEntry) ([]byte, error) {
	if len(entries) == 0 {
		return nil, school.InvalidInput("该月份没有已批准的工时记录")
	}
	students := make(map[int32]bool)
	tasks := make(map[int32]bool)
	locations := []string{"明德学生社区"}
	locationSeen := map[string]bool{"明德学生社区": true}
	var work []string
	var totalMinutes int32
	for _, entry := range entries {
		students[entry.StudentID] = true
		totalMinutes += entry.Minutes
		if !tasks[entry.TaskID] {
			tasks[entry.TaskID] = true
			location := strings.TrimSpace(entry.Location)
			if location != "" && !locationSeen[location] {
				locations = append(locations, location)
				locationSeen[location] = true
			}
			if description := strings.TrimSpace(entry.Description); description != "" {
				work = append(work, description)
			}
		}
	}
	tenths := school.HourTenths(totalMinutes)
	end := month.AddDate(0, 1, -1)
	values := docx.PlaceholderMap{
		"month":     strconv.Itoa(int(month.Month())),
		"period":    fmt.Sprintf("%d年%d月1日——%d年%d月%d日", month.Year(), month.Month(), end.Year(), end.Month(), end.Day()),
		"locations": strings.Join(locations, "、"),
		"people":    strconv.Itoa(len(students)),
		"hours":     strconv.FormatFloat(float64(tenths)/10, 'f', -1, 64),
		"average":   strconv.FormatFloat(float64(totalMinutes)/60/float64(len(students)), 'f', 2, 64),
		"work":      strings.Join(work, "；"),
	}
	applicationDocumentMu.Lock()
	defer applicationDocumentMu.Unlock()
	doc, err := docx.OpenBytes(applicationTemplate)
	if err != nil {
		return nil, err
	}
	defer doc.Close()
	if err := doc.ReplaceAll(values); err != nil {
		return nil, err
	}
	var result bytes.Buffer
	if err := doc.Write(&result); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}
