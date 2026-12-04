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
		{StudentID: 1, Minutes: 60, ProofBy: "教师甲", Number: "001", Project: "活动甲", StartsAt: "2024-01-31T16:00:00Z", CheckIn: "2024-01-31T16:05:00Z", CheckOut: "2024-02-01T16:02:00Z"},
		{StudentID: 1, Minutes: 72, Number: "001", Project: "活动乙", StartsAt: "2024-02-29T15:59:59Z"},
	}, scope, beijing)
	require.NoError(t, err)
	require.Equal(t, "2024-02-01", batch.StartDate)
	require.Equal(t, "2024-02-29", batch.EndDate)
	require.EqualValues(t, 22, batch.HourTenths)
	require.EqualValues(t, 1, batch.StudentCount)
	require.Len(t, rows, 2)
	require.Equal(t, "活动甲", rows[0].Project)
	require.Equal(t, "教师甲", rows[0].ProofBy)
	require.Equal(t, "2024/02/01", rows[0].ServiceDate)
	require.Equal(t, "00:05", rows[0].CheckIn)
	require.Equal(t, "00:02（次日）", rows[0].CheckOut)
	require.Equal(t, "活动乙", rows[1].Project)
}

func TestExportScopeValidation(t *testing.T) {
	for _, input := range []ExportRequest{
		{}, {Month: "2024-13"}, {Month: "2024-02", TaskID: 1}, {TaskID: -1}, {TaskID: 1, StartDate: "2024-02-01"},
	} {
		_, err := parseScope(input, time.UTC)
		require.ErrorIs(t, err, school.ErrInvalid)
	}
}

func TestExportSumsMinutesBeforeDisplayRounding(t *testing.T) {
	scope, err := parseScope(ExportRequest{Month: "2026-12"}, time.UTC)
	require.NoError(t, err)
	credits := []school.ExportCredit{}
	for id := int32(1); id <= 3; id++ {
		credits = append(credits, school.ExportCredit{StudentID: id, Minutes: 1, Number: "001", Project: "活动", StartsAt: "2026-12-04T00:00:00Z"})
	}
	batch, rows, err := summarizeCredits(credits, scope, time.UTC)
	require.NoError(t, err)
	require.EqualValues(t, 1, batch.HourTenths)
	require.Len(t, rows, 3)
	require.EqualValues(t, 1, rows[0].Minutes)
}
