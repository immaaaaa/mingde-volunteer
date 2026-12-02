package api

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestApplicationDocument(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	data, err := applicationDocument(month, []school.MonthlyAttendanceEntry{
		{TaskID: 1, StudentID: 1, Location: "礼堂 & 门口", Description: "布置会场", Minutes: 120},
		{TaskID: 1, StudentID: 2, Location: "礼堂 & 门口", Description: "布置会场", Minutes: 60},
		{TaskID: 2, StudentID: 1, Location: "图书馆", Description: "整理图书", Minutes: 30},
	})
	require.NoError(t, err)
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	var xml string
	for _, file := range archive.File {
		if file.Name == "word/document.xml" {
			reader, err := file.Open()
			require.NoError(t, err)
			content, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.NoError(t, reader.Close())
			xml = string(content)
		}
	}
	for _, text := range []string{"2026年11月1日——2026年11月30日", "礼堂 &amp; 门口", "图书馆", "布置会场；整理图书", "3.5", "1.75"} {
		require.Contains(t, xml, text)
	}
	require.NotContains(t, xml, "{month}")
	require.NotContains(t, xml, "{work}")
}
