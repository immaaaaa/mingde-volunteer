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
