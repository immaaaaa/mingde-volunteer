package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
)

func TestOpenUpgradesSchoolProfiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: dir, DSN: filepath.Join(dir, "school.db")}
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))
	db := driver.GetDB()
	_, err = db.ExecContext(ctx, schemaV1)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "CREATE TABLE school_schema (version INTEGER PRIMARY KEY); INSERT INTO school_schema VALUES (1)")
	require.NoError(t, err)
	teacher, err := base.CreateUser(ctx, &store.User{Username: "teacher", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO school_profile VALUES (?,'teacher','')", teacher.ID)
	require.NoError(t, err)
	student, err := base.CreateUser(ctx, &store.User{Username: "legacy-student", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO school_profile VALUES (?,'student','一班')", student.ID)
	require.NoError(t, err)

	s, err := Open(ctx, base)
	require.NoError(t, err)
	a, err := s.Actor(ctx, school.Account{ID: teacher.ID, Username: teacher.Username})
	require.NoError(t, err)
	require.Equal(t, "teacher", a.Role)
	empty, err := s.TeacherProfile(ctx, a)
	require.NoError(t, err)
	require.Empty(t, empty)
	details := school.TeacherProfile{Faculty: "理学院", Position: "讲师"}
	require.NoError(t, s.UpdateTeacherProfile(ctx, a, details))
	s, err = Open(ctx, base)
	require.NoError(t, err)
	saved, err := s.TeacherProfile(ctx, a)
	require.NoError(t, err)
	require.Equal(t, details, saved)

	studentActor, err := s.Actor(ctx, school.Account{ID: student.ID, Username: student.Username})
	require.NoError(t, err)
	missing, err := s.VolunteerNumber(ctx, studentActor)
	require.NoError(t, err)
	require.Empty(t, missing)
	require.NoError(t, s.BindVolunteerNumber(ctx, studentActor, " 00001 "))
	require.ErrorIs(t, s.BindVolunteerNumber(ctx, studentActor, "00002"), school.ErrConflict)
	number, err := s.VolunteerNumber(ctx, studentActor)
	require.NoError(t, err)
	require.Equal(t, "00001", number)
}

func TestOpenPreservesArchivedExportWhenLegacyApprovalIsRevoked(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: dir, DSN: filepath.Join(dir, "school.db")}
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))

	db := driver.GetDB()
	for _, schema := range []string{schemaV1, schemaV2, schemaV3, schemaV4, schemaV5, schemaV6} {
		_, err = db.ExecContext(ctx, schema)
		require.NoError(t, err)
	}
	teacher, err := base.CreateUser(ctx, &store.User{Username: "teacher", Role: store.RoleUser})
	require.NoError(t, err)
	student, err := base.CreateUser(ctx, &store.User{Username: "student", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `CREATE TABLE school_schema (version INTEGER PRIMARY KEY);
		INSERT INTO school_schema VALUES (6);`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes)
		VALUES (1,?,'测试活动','','','2026-01-02T00:00:00Z','2026-01-01T00:00:00Z',1,60)`, teacher.ID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_enrollment(id,task_id,student_id,status,reviewed_by,reviewed_at)
		VALUES (1,1,?,'approved',?,?)`, student.ID, teacher.ID, now())
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO school_credit VALUES (1,60)")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_hours_export
		(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json,state,changed_at)
		VALUES (1,'2026-01-02','2026-01-02','教师','教师',?,?,1,1,10,'[{"Number":"00001","HourTenths":10}]','archived',?)`,
		teacher.ID, now(), now())
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO school_hours_export_item VALUES (1,1,1)")
	require.NoError(t, err)

	s, err := Open(ctx, base)
	require.NoError(t, err)
	who := school.Actor{ID: teacher.ID, Role: "teacher"}
	require.NoError(t, s.RevokeReview(ctx, who, 1, 0))
	archive, rows, err := s.HoursExportDownload(ctx, who, 1)
	require.NoError(t, err)
	require.Equal(t, "archived", archive.State)
	require.NotEmpty(t, archive.InvalidatedAt)
	require.Equal(t, []school.HoursExportRow{{Number: "00001", HourTenths: 10}}, rows)
	records, err := s.HoursRecords(ctx, who, false)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "submitted", records[0].Status)
	require.Zero(t, records[0].ApprovedMinutes)
	require.NoError(t, s.RestoreHoursExport(ctx, who, 1))
}
