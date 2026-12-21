package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestHistoryImport(t *testing.T) {
	s, _, admin, teacher, _ := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2026, 10, 2, 10, 0, 0, 0, time.FixedZone("CST", 28800))
	r := school.HistoryRow{Number: "0000001234", Name: "学生甲", Witness: "teacher", Title: "迎新", Project: "迎新", Start: start, End: start.Add(time.Hour), Minutes: 60}
	rows := []school.HistoryRow{r, r}
	_, err := s.ImportHistory(ctx, teacher, rows, true)
	require.ErrorIs(t, err, school.ErrForbidden)
	preview, err := s.ImportHistory(ctx, admin, rows, false)
	require.NoError(t, err)
	require.Equal(t, 1, preview.Rows)
	result, err := s.ImportHistory(ctx, admin, rows, true)
	require.NoError(t, err)
	require.Equal(t, preview, result)
	result, err = s.ImportHistory(ctx, admin, rows, true)
	require.NoError(t, err)
	require.Zero(t, result.Rows)
	reg := school.Registration{Username: "1234567890", Name: "其他", VolunteerNumber: r.Number, Phone: "13800138001", Hash: "hash"}
	require.Error(t, s.Register(ctx, reg))
	reg.Name = r.Name
	require.NoError(t, s.Register(ctx, reg))
	var id int32
	require.NoError(t, s.db.QueryRow("SELECT id FROM school_registration WHERE username=?", reg.Username).Scan(&id))
	require.NoError(t, s.ReviewRegistration(ctx, admin, id, true, ""))
	var minutes int
	require.NoError(t, s.db.QueryRow("SELECT SUM(c.minutes) FROM school_credit c JOIN school_enrollment e ON e.id=c.enrollment_id JOIN user u ON u.id=e.student_id WHERE u.username=?", reg.Username).Scan(&minutes))
	require.Equal(t, 60, minutes)
	var taskID int32
	require.NoError(t, s.db.QueryRow("SELECT id FROM school_task WHERE title='迎新'").Scan(&taskID))
	detail, err := s.ActivityDetail(ctx, admin, taskID)
	require.NoError(t, err)
	require.Len(t, detail.Records, 1)
	require.False(t, detail.Records[0].HasSignature)
	require.False(t, detail.Records[0].SignatureRequired, "imported records do not require a make-up signature")
}

func TestHistoryFailureAndAutoRegister(t *testing.T) {
	s, _, admin, _, _ := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Now().Add(-48 * time.Hour)
	r := school.HistoryRow{Number: "0000001234", Name: "学生甲", Witness: "teacher", Title: "迎新", Project: "迎新", Start: start, End: start.Add(time.Hour), Minutes: 60}
	_, err := s.db.Exec("CREATE TRIGGER fail_credit BEFORE INSERT ON school_credit BEGIN SELECT RAISE(ABORT,'interrupted'); END")
	require.NoError(t, err)
	_, err = s.ImportHistory(ctx, admin, []school.HistoryRow{r}, true)
	require.Error(t, err)
	var count int
	require.NoError(t, s.db.QueryRow("SELECT (SELECT COUNT(*) FROM school_historical_student)+(SELECT COUNT(*) FROM school_task)").Scan(&count))
	require.Zero(t, count)
	_, err = s.db.Exec("DROP TRIGGER fail_credit")
	require.NoError(t, err)
	_, err = s.ImportHistory(ctx, admin, []school.HistoryRow{r}, true)
	require.NoError(t, err)
	require.NoError(t, s.SetRegistrationWindow(ctx, admin, time.Hour))
	auto, err := s.RegisterStudent(ctx, school.Registration{Username: "1234567890", Name: r.Name, VolunteerNumber: r.Number, Phone: "13800138001", Hash: "hash"})
	require.NoError(t, err)
	require.True(t, auto)
	tx, err := s.db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	credits, err := exportableHours(ctx, tx, school.HoursExportScope{Start: start.Add(-time.Hour), End: start.Add(time.Hour)})
	require.NoError(t, err)
	require.Empty(t, credits)
	require.NoError(t, tx.QueryRow("SELECT COUNT(*) FROM school_historical_student").Scan(&count))
	require.Zero(t, count)
}

func TestMonthlyExportIncludesHistoryAndOverlappingBatches(t *testing.T) {
	s, _, admin, _, _ := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.FixedZone("CST", 28800))
	scope := school.HoursExportScope{Month: "2026-10", Start: start, End: start.AddDate(0, 1, 0)}
	for _, date := range []time.Time{start, scope.End} {
		row := school.HistoryRow{Number: "0000001234", Name: "学生甲", Witness: "teacher", Title: "迎新", Project: "迎新", Start: date, End: date.Add(time.Hour), Minutes: 60}
		_, err := s.ImportHistory(ctx, admin, []school.HistoryRow{row}, true)
		require.NoError(t, err)
	}
	var enrollment int32
	export := func() int32 {
		batch, err := s.CreateHoursExport(ctx, admin, scope, "", func(credits []school.ExportCredit) (school.HoursExport, []school.HoursExportRow, error) {
			require.Len(t, credits, 1)
			require.Equal(t, start.UTC().Format(time.RFC3339), credits[0].StartsAt)
			enrollment = credits[0].EnrollmentID
			return school.HoursExport{HourTenths: 10}, []school.HoursExportRow{{Number: credits[0].Number}}, nil
		})
		require.NoError(t, err)
		return batch.ID
	}
	first := export()
	second := export()
	require.NoError(t, s.ArchiveHoursExport(ctx, admin, first))
	third := export()
	records, err := s.HoursRecords(ctx, admin, true)
	require.NoError(t, err)
	require.Len(t, records, 2)
	require.NoError(t, s.transact(ctx, func(tx *sql.Tx) error {
		return revokeExportItem(ctx, tx, enrollment, now())
	}))
	archive, rows, err := s.HoursExportDownload(ctx, admin, first)
	require.NoError(t, err)
	require.NotEmpty(t, archive.InvalidatedAt)
	require.Equal(t, "0000001234", rows[0].Number)
	for _, id := range []int32{second, third} {
		_, _, err = s.HoursExportDownload(ctx, admin, id)
		require.Error(t, err)
	}
}
