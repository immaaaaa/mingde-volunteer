package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) monthlyAttendance(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	month, err := time.ParseInLocation("2006-01", r.URL.Query().Get("month"), zone)
	if err != nil {
		httpFailure(w, school.InvalidInput("请选择有效月份"))
		return
	}
	entries, err := s.store.MonthlyAttendance(r.Context(), actor, month, month.AddDate(0, 1, 0))
	if err != nil {
		httpFailure(w, err)
		return
	}
	if r.URL.Query().Get("preview") == "1" {
		missing := 0
		for _, entry := range entries {
			if len(entry.Signature) == 0 || entry.CheckIn == "" || entry.CheckOut == "" || entry.Phone == "" || entry.Number == "" || entry.StudentNumber == "" {
				missing++
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		_ = json.NewEncoder(w).Encode(map[string]int{"count": len(entries), "missing": missing})
		return
	}
	data, err := monthlyAttendanceWorkbook(month, entries)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeWorkbookDownload(w, "签到表_"+month.Format("2006-01")+".xlsx", data)
}

func monthlyAttendanceWorkbook(month time.Time, entries []school.MonthlyAttendanceEntry) ([]byte, error) {
	var sheet, anchors strings.Builder
	fmt.Fprintf(&sheet, `<worksheet xmlns="%s" xmlns:r="%s"><sheetFormatPr defaultRowHeight="20"/><cols>`, workbookSheetNS, workbookDocumentNS)
	for i, width := range []int{16, 12, 18, 14, 14, 18, 14, 17, 20, 45} {
		fmt.Fprintf(&sheet, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, width)
	}
	sheet.WriteString(`</cols><sheetData><row r="1" ht="38" customHeight="1">`)
	writeHoursCell(&sheet, 1, 0, 10, fmt.Sprintf("明德书院义工服务签到表（%d年%d月）", month.Year(), month.Month()))
	sheet.WriteString(`</row><row r="2" ht="32" customHeight="1">`)
	for column, label := range []string{"义工号", "姓名", "学号", "日期", "签到时间", "签退时间", "时长（小时）", "手机号", "签名", "备注"} {
		writeHoursCell(&sheet, 2, column, 1, label)
	}
	sheet.WriteString(`</row>`)
	type projectKey struct {
		taskID int32
		title  string
	}
	var previous projectKey
	row := 2
	var images [][]byte
	var groupRows []int
	type rowRange struct{ first, last int }
	var remarks []rowRange
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	type groupSummary struct{ count, minutes int }
	groups := make(map[projectKey]groupSummary)
	for _, entry := range entries {
		key := projectKey{entry.TaskID, entry.Title}
		group := groups[key]
		group.count++
		group.minutes += int(entry.Minutes)
		groups[key] = group
	}
	for _, entry := range entries {
		activity, err := time.Parse(time.RFC3339, entry.StartsAt)
		if err != nil {
			return nil, err
		}
		key := projectKey{entry.TaskID, entry.Title}
		if key != previous {
			if len(remarks) > 0 {
				remarks[len(remarks)-1].last = row
			}
			row++
			groupRows = append(groupRows, row)
			remarks = append(remarks, rowRange{first: row + 1})
			fmt.Fprintf(&sheet, `<row r="%d" ht="26" customHeight="1">`, row)
			group := groups[key]
			writeHoursCell(&sheet, row, 0, 12, fmt.Sprintf("%s · 活动日期：%s · %d 人次 / %d.%d 小时",
				entry.Title, activity.In(zone).Format("2006/01/02"), group.count, school.HourTenths(int32(group.minutes))/10, school.HourTenths(int32(group.minutes))%10))
			sheet.WriteString(`</row>`)
			previous = key
		}
		row++
		// Column J fits roughly 20 Chinese characters per line across the merged rows.
		lines := (utf8.RuneCountInString(entry.Description) + 19) / 20
		height := min(409, max(42, (lines*20+groups[key].count-1)/groups[key].count))
		fmt.Fprintf(&sheet, `<row r="%d" ht="%d" customHeight="1">`, row, height)
		writeHoursCell(&sheet, row, 0, 2, entry.Number)
		writeHoursCell(&sheet, row, 1, 2, entry.Name)
		writeHoursCell(&sheet, row, 2, 2, entry.StudentNumber)
		writeHoursCell(&sheet, row, 3, 2, activity.In(zone).Format("2006/01/02"))
		for col, value := range []string{entry.CheckIn, entry.CheckOut} {
			formatted := ""
			if value != "" {
				stamp, err := time.Parse(time.RFC3339, value)
				if err != nil {
					return nil, err
				}
				formatted = stamp.In(zone).Format("15:04")
				if col == 1 && stamp.In(zone).Format("2006-01-02") != activity.In(zone).Format("2006-01-02") {
					formatted += "（次日）"
				}
			}
			writeHoursCell(&sheet, row, col+4, 2, formatted)
		}
		hours := school.HourTenths(entry.Minutes)
		fmt.Fprintf(&sheet, `<c r="G%d" s="5"><v>%d.%d</v></c>`, row, hours/10, hours%10)
		writeHoursCell(&sheet, row, 7, 2, entry.Phone)
		if row == remarks[len(remarks)-1].first {
			writeHoursCell(&sheet, row, 9, 7, entry.Description)
		} else {
			writeHoursCell(&sheet, row, 9, 2, "")
		}
		sheet.WriteString(`</row>`)
		if len(entry.Signature) > 0 {
			images = append(images, entry.Signature)
			fmt.Fprintf(&anchors, `<xdr:twoCellAnchor editAs="oneCell"><xdr:from><xdr:col>8</xdr:col><xdr:colOff>30000</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>20000</xdr:rowOff></xdr:from><xdr:to><xdr:col>9</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to><xdr:pic><xdr:nvPicPr><xdr:cNvPr id="%d" name="Signature %d"/><xdr:cNvPicPr/></xdr:nvPicPr><xdr:blipFill><a:blip r:embed="rId%d"/><a:stretch><a:fillRect/></a:stretch></xdr:blipFill><xdr:spPr><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr></xdr:pic><xdr:clientData/></xdr:twoCellAnchor>`, row-1, row, len(images), len(images), len(images))
		}
	}
	if len(remarks) > 0 {
		remarks[len(remarks)-1].last = row
	}
	mergedRemarks := 0
	for _, group := range remarks {
		if group.last > group.first {
			mergedRemarks++
		}
	}
	fmt.Fprintf(&sheet, `</sheetData><mergeCells count="%d"><mergeCell ref="A1:J1"/>`, 1+len(groupRows)+mergedRemarks)
	for _, groupRow := range groupRows {
		fmt.Fprintf(&sheet, `<mergeCell ref="A%d:J%d"/>`, groupRow, groupRow)
	}
	for _, group := range remarks {
		if group.last > group.first {
			fmt.Fprintf(&sheet, `<mergeCell ref="J%d:J%d"/>`, group.first, group.last)
		}
	}
	sheet.WriteString(`</mergeCells>`)
	if len(images) > 0 {
		sheet.WriteString(`<drawing r:id="rId1"/>`)
	}
	sheet.WriteString(`</worksheet>`)
	base, err := singleSheetWorkbook("签到表", attendanceStyles, attendanceTheme, sheet.String())
	if err != nil || len(images) == 0 {
		return base, err
	}
	reader, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		return nil, err
	}
	var result bytes.Buffer
	writer := zip.NewWriter(&result)
	for _, file := range reader.File {
		source, err := file.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(source)
		source.Close()
		if err != nil {
			return nil, err
		}
		if file.Name == "[Content_Types].xml" {
			content = bytes.Replace(content, []byte("</Types>"), []byte(`<Default Extension="png" ContentType="image/png"/><Override PartName="/xl/drawings/drawing1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawing+xml"/></Types>`), 1)
		}
		dest, err := writer.Create(file.Name)
		if err != nil {
			return nil, err
		}
		if _, err = dest.Write(content); err != nil {
			return nil, err
		}
	}
	parts := map[string]string{
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships xmlns="` + workbookPackageNS + `"><Relationship Id="rId1" Type="` + workbookDocumentNS + `/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml":            `<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + workbookDocumentNS + `">` + anchors.String() + `</xdr:wsDr>`,
	}
	var relationships strings.Builder
	relationships.WriteString(`<Relationships xmlns="` + workbookPackageNS + `">`)
	for i, image := range images {
		fmt.Fprintf(&relationships, `<Relationship Id="rId%d" Type="%s/image" Target="../media/signature%d.png"/>`, i+1, workbookDocumentNS, i+1)
		dest, err := writer.Create(fmt.Sprintf("xl/media/signature%d.png", i+1))
		if err != nil {
			return nil, err
		}
		if _, err = dest.Write(image); err != nil {
			return nil, err
		}
	}
	relationships.WriteString(`</Relationships>`)
	parts["xl/drawings/_rels/drawing1.xml.rels"] = relationships.String()
	for name, content := range parts {
		dest, err := writer.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err = io.WriteString(dest, content); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}
