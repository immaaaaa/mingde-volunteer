package volunteer

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
	schoolsqlite "github.com/usememos/memos/store/volunteer/sqlite"
)

func historyWorkbookFixture(t *testing.T) (*schoolsqlite.Store, school.Actor, *sql.DB) {
	t.Helper()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: t.TempDir()}
	p.DSN = filepath.Join(p.Data, "test.db")
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(t.Context()))
	s, err := schoolsqlite.Open(t.Context(), base)
	require.NoError(t, err)
	root, err := base.CreateUser(t.Context(), &store.User{Username: "root", Nickname: "root", Role: store.RoleAdmin})
	require.NoError(t, err)
	_, err = base.CreateUser(t.Context(), &store.User{Username: "teacher", Nickname: "teacher", Role: store.RoleUser})
	require.NoError(t, err)
	admin, err := s.Actor(t.Context(), school.Account{ID: root.ID, Username: "root", Admin: true})
	require.NoError(t, err)
	return s, admin, driver.GetDB()
}

func TestHistoryWorkbooks(t *testing.T) {
	if os.Getenv("SCHOOL_HISTORY_09") == "" {
		t.Skip("local workbooks only")
	}
	s, admin, db := historyWorkbookFixture(t)
	var rows []school.HistoryRow
	witnesses := map[string]bool{}
	for _, m := range []string{"09", "10", "11"} {
		data, err := os.ReadFile(os.Getenv("SCHOOL_HISTORY_" + m))
		require.NoError(t, err)
		batch, err := ReadHistory(data)
		require.NoError(t, err, m)
		for _, r := range batch {
			witnesses[r.Witness] = true
		}
		rows = append(rows, batch...)
	}
	for name := range witnesses {
		_, err := db.Exec("UPDATE user SET nickname=? WHERE username=?", name, []string{"root", "teacher"}[len(witnesses)-1])
		require.NoError(t, err)
		delete(witnesses, name)
	}
	p, err := s.ImportHistory(t.Context(), admin, rows, true)
	require.NoError(t, err)
	require.Equal(t, 287, p.Rows)
	require.Equal(t, 111, p.People)
	require.Equal(t, 51810, p.Minutes)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM school_task WHERE title LIKE '辩论赛%'").Scan(&count))
	require.Equal(t, 5, count)
	for month, want := range map[string][2]int{"09": {37, 9330}, "10": {101, 14850}, "11": {149, 27630}} {
		var n, minutes int
		require.NoError(t, db.QueryRow("SELECT COUNT(*),SUM(minutes) FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id WHERE strftime('%m',e.check_in,'+8 hours')=?", month).Scan(&n, &minutes))
		require.Equal(t, want, [2]int{n, minutes})
	}
	again, err := s.ImportHistory(t.Context(), admin, rows, true)
	require.NoError(t, err)
	require.Equal(t, 287, again.Skipped)
}

func TestHistoryProjectPositions(t *testing.T) {
	s, admin, db := historyWorkbookFixture(t)
	ctx := t.Context()
	var input []school.HistoryRow
	for i, project := range []string{"迎新-引导-A区、签到", "迎新 - 签到及布置", "迎新-签到及布置"} {
		row, ok := parseService([10]string{1: []string{"0000012345", "0000012346", "0000012347"}[i], 2: "同学", 3: project, 4: "2026/10/01", 5: "09:00", 6: "10:00", 7: "1", 9: "root"})
		require.True(t, ok)
		input = append(input, row)
	}
	result, err := s.ImportHistory(ctx, admin, input, true)
	require.NoError(t, err)
	require.Len(t, result.Activities, 1)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM school_task_position p JOIN school_task t ON t.id=p.task_id WHERE t.title='迎新' AND p.name IN ('引导-A区、签到','签到及布置')").Scan(&count))
	require.Equal(t, 2, count)
	b, err := CreateHoursExport(ctx, s, admin, ExportRequest{Month: "2026-10"})
	require.NoError(t, err)
	_, rows, err := s.HoursExportDownload(ctx, admin, b.ID)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	for _, row := range rows {
		require.Equal(t, "引导-A区、签到、布置", row.Description)
	}
	require.ElementsMatch(t, []string{"迎新-引导-A区、签到", "迎新-签到及布置", "迎新-签到及布置"}, []string{rows[0].Project, rows[1].Project, rows[2].Project})
}
