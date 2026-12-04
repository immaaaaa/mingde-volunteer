package sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
)

func TestRepeatedMigrationRetainsSignedCreditsProofsAndExports(t *testing.T) {
	ctx := t.Context()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: t.TempDir()}
	p.DSN = filepath.Join(p.Data, "upgrade.db")
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))
	db := driver.GetDB()
	for _, schema := range []string{schemaV1, schemaV2, schemaV3, schemaV4, schemaV5, schemaV6, schemaV7, schemaV8, schemaV9, schemaV10} {
		_, err := db.ExecContext(ctx, schema)
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, "CREATE TABLE school_schema(version INTEGER PRIMARY KEY); INSERT INTO school_schema VALUES(10)")
	require.NoError(t, err)
	teacher, err := base.CreateUser(ctx, &store.User{Username: "teacher", Role: store.RoleUser})
	require.NoError(t, err)
	student, err := base.CreateUser(ctx, &store.User{Username: "student", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes) VALUES(1,?,'历史活动','说明','书院','2026-11-01T01:00:00Z','2026-11-01T00:00:00Z',10,60)`, teacher.ID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_enrollment(id,task_id,student_id,status,signature,signature_required,check_in,check_out,review_revision,entered_by,requested_minutes) VALUES(7,1,?,'approved',?,1,'2026-11-01T01:00:00Z','2026-11-01T02:00:00Z',3,?,60)`, student.ID, []byte("original signature"), teacher.ID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_credit VALUES(7,60); INSERT INTO school_proof VALUES('proof-one',7,'image/png',100)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO school_hours_export(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json,state) VALUES(1,'2026-11-01','2026-11-30','','',?,'2026-12-01T00:00:00Z',1,1,10,'[]','archived'); INSERT INTO school_hours_export_item VALUES(1,7,1)`, teacher.ID)
	require.NoError(t, err)
	s, err := Open(ctx, base)
	require.NoError(t, err)
	var signature []byte
	var revision, minutes, enteredBy int32
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT e.signature,e.review_revision,c.minutes,e.entered_by FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id JOIN school_proof p ON p.enrollment_id=e.id JOIN school_hours_export_item item ON item.enrollment_id=e.id WHERE e.id=7`).Scan(&signature, &revision, &minutes, &enteredBy))
	require.Equal(t, []byte("original signature"), signature)
	require.EqualValues(t, 3, revision)
	require.EqualValues(t, 60, minutes)
	require.Equal(t, teacher.ID, enteredBy)
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	require.NoError(t, err)
	defer rows.Close()
	require.False(t, rows.Next())
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	_, err = Open(ctx, base)
	require.NoError(t, err)
}
