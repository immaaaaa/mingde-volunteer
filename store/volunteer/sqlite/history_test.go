package sqlite

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	history "github.com/usememos/memos/core/volunteer"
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

func TestHistoryWorkbooks(t *testing.T) {
	if os.Getenv("SCHOOL_HISTORY_09") == "" {
		t.Skip("local workbooks only")
	}
	s, _, admin, _, _ := schoolChangesFixture(t)
	var rows []school.HistoryRow
	witnesses := map[string]bool{}
	for _, m := range []string{"09", "10", "11"} {
		data, err := os.ReadFile(os.Getenv("SCHOOL_HISTORY_" + m))
		require.NoError(t, err)
		batch, err := history.ReadHistory(data)
		require.NoError(t, err, m)
		for _, r := range batch {
			witnesses[r.Witness] = true
		}
		rows = append(rows, batch...)
	}
	for name := range witnesses {
		_, err := s.db.Exec("UPDATE user SET nickname=? WHERE username=?", name, []string{"root", "teacher"}[len(witnesses)-1])
		require.NoError(t, err)
		delete(witnesses, name)
	}
	p, err := s.ImportHistory(t.Context(), admin, rows, true)
	require.NoError(t, err)
	require.Equal(t, 287, p.Rows)
	require.Equal(t, 111, p.People)
	require.Equal(t, 51810, p.Minutes)
	var count int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM school_task WHERE title LIKE '辩论赛%'").Scan(&count))
	require.Equal(t, 5, count)
	for month, want := range map[string][2]int{"09": {37, 9330}, "10": {101, 14850}, "11": {149, 27630}} {
		var n, minutes int
		require.NoError(t, s.db.QueryRow("SELECT COUNT(*),SUM(minutes) FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id WHERE strftime('%m',e.check_in,'+8 hours')=?", month).Scan(&n, &minutes))
		require.Equal(t, want, [2]int{n, minutes})
	}
	again, err := s.ImportHistory(t.Context(), admin, rows, true)
	require.NoError(t, err)
	require.Equal(t, 287, again.Skipped)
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
