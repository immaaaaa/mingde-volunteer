package api

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/core/volunteer"
	school "github.com/usememos/memos/store/volunteer"
)

func TestMonthlyAttendanceWorkbook(t *testing.T) {
	var signature bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(1, 1, color.Black)
	require.NoError(t, png.Encode(&signature, img))
	month := time.Date(2026, 10, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	data, err := monthlyAttendanceWorkbook(month, []school.MonthlyAttendanceEntry{{
		TaskID: 1, Title: "测试活动", Description: "引导-A区、签到", StartsAt: "2026-10-31T15:00:00Z",
		Number: "00001", Name: "学生", StudentNumber: "0012345678", Phone: "13800138000", CheckIn: "2026-10-31T15:00:00Z",
		CheckOut: "2026-10-31T17:00:00Z", Minutes: 120, Signature: signature.Bytes(),
	}, {
		TaskID: 1, Title: "测试活动", Description: "引导-A区、签到", StartsAt: "2026-10-31T15:00:00Z",
		Number: "00002", Name: "学生二", Minutes: 60,
	}, {
		TaskID: 1, Title: "另一活动", Description: "引导-A区、签到", StartsAt: "2026-10-31T15:00:00Z",
		Number: "00003", Name: "学生三", Minutes: 60,
	}})
	require.NoError(t, err)
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	parts := make(map[string][]byte)
	for _, file := range archive.File {
		f, err := file.Open()
		require.NoError(t, err)
		parts[file.Name], err = io.ReadAll(f)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		if file.Name != "xl/media/signature1.png" {
			var value any
			require.NoError(t, xml.Unmarshal(parts[file.Name], &value), file.Name)
		}
	}
	require.Contains(t, string(parts["xl/worksheets/sheet1.xml"]), "01:00（次日）")
	require.Equal(t, 2, bytes.Count(parts["xl/worksheets/sheet1.xml"], []byte("引导-A区、签到")))
	require.Contains(t, string(parts["xl/worksheets/sheet1.xml"]), "2 人次 / 3.0 小时")
	require.Contains(t, string(parts["xl/worksheets/sheet1.xml"]), `<mergeCell ref="J4:J5"/>`)
	require.NotContains(t, string(parts["xl/worksheets/sheet1.xml"]), `<mergeCell ref="J7:J7"/>`)
	require.Contains(t, string(parts["xl/worksheets/sheet1.xml"]), `<c r="C4" s="2" t="inlineStr"><is><t xml:space="preserve">0012345678</t>`)
	require.Contains(t, string(parts["xl/drawings/drawing1.xml"]), `<xdr:col>8</xdr:col>`)
	require.Equal(t, signature.Bytes(), parts["xl/media/signature1.png"])
	require.Contains(t, string(parts["xl/drawings/drawing1.xml"]), `r:embed="rId1"`)
}

func TestPositionWorkbookRoundTrip(t *testing.T) {
	rows := []school.HoursExportRow{}
	for _, project := range []string{"迎新-引导-A区", "迎新-签到", "普通活动"} {
		rows = append(rows, school.HoursExportRow{Project: project, Number: "0000012345", Name: "学生", ServiceDate: "2026/10/01", CheckIn: "09:00", CheckOut: "10:00", HourTenths: 10, ProofBy: "teacher"})
	}
	data, err := hoursWorkbook(school.HoursExport{}, rows)
	require.NoError(t, err)
	got, err := volunteer.ReadHistory(data)
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, "迎新", got[0].Title)
	require.Equal(t, "引导-A区", got[0].Position)
	require.Equal(t, "签到", got[1].Position)
	require.Empty(t, got[2].Position)
}
