package volunteer

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestExportMonthScope(t *testing.T) {
	beijing := time.FixedZone("Asia/Shanghai", 8*60*60)
	scope, err := parseScope(ExportRequest{Month: "2024-02"}, beijing)
	require.NoError(t, err)
	require.Equal(t, "2024-01-31T16:00:00Z", scope.Start.UTC().Format(time.RFC3339))
	require.Equal(t, "2024-02-29T16:00:00Z", scope.End.UTC().Format(time.RFC3339))
	batch, rows, err := summarizeCredits([]school.ExportCredit{
		{StudentID: 1, Minutes: 60, Number: "001", Project: "活动甲", StartsAt: "2024-01-31T16:00:00Z"},
		{StudentID: 1, Minutes: 72, Number: "001", Project: "活动乙", StartsAt: "2024-02-29T15:59:59Z"},
	}, scope, beijing)
	require.NoError(t, err)
	require.Equal(t, "2024-02-01", batch.StartDate)
	require.Equal(t, "2024-02-29", batch.EndDate)
	require.EqualValues(t, 22, batch.HourTenths)
	require.Equal(t, []school.HoursExportRow{{Number: "001", Project: "校园志愿服务汇总", HourTenths: 22}}, rows)
}

func TestExportScopeValidation(t *testing.T) {
	for _, input := range []ExportRequest{
		{}, {Month: "2024-13"}, {Month: "2024-02", TaskID: 1}, {TaskID: -1}, {TaskID: 1, StartDate: "2024-02-01"},
	} {
		_, err := parseScope(input, time.UTC)
		require.ErrorIs(t, err, school.ErrInvalid)
	}
}
