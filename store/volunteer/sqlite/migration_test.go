package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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
	phone, err := s.StudentPhone(ctx, studentActor)
	require.NoError(t, err)
	require.Empty(t, phone)
	require.ErrorIs(t, s.SetStudentPhone(ctx, studentActor, "123"), school.ErrInvalid)
	require.NoError(t, s.SetStudentPhone(ctx, studentActor, "13800138000"))
	phone, err = s.StudentPhone(ctx, studentActor)
	require.NoError(t, err)
	require.Equal(t, "13800138000", phone)
	_, err = s.StudentPhone(ctx, a)
	require.ErrorIs(t, err, school.ErrForbidden)
	missing, err := s.VolunteerNumber(ctx, studentActor)
	require.NoError(t, err)
	require.Empty(t, missing)
	require.NoError(t, s.BindVolunteerNumber(ctx, studentActor, " 00001 "))
	require.NoError(t, s.BindVolunteerNumber(ctx, studentActor, "00002"))
	number, err := s.VolunteerNumber(ctx, studentActor)
	require.NoError(t, err)
	require.Equal(t, "00002", number)
}

func TestAdjustedHoursAlignCheckout(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: dir, DSN: filepath.Join(dir, "school.db")}
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))
	s, err := Open(ctx, base)
	require.NoError(t, err)
	u, err := base.CreateUser(ctx, &store.User{Username: "alignment-student", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes) VALUES (1,?,'活动','','','2099-01-01T15:00:00Z','2099-01-01T14:00:00Z',10,60)`, u.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_enrollment(id,task_id,student_id,status,check_in) VALUES (1,1,?,'approved','2099-01-01T15:05:00Z'); INSERT INTO school_credit VALUES (1,60)`, u.ID)
	require.NoError(t, err)
	require.NoError(t, s.AdjustHours(ctx, school.Actor{ID: u.ID, Role: "admin"}, 1, 0, 120, "", true))
	var in, out string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT check_in,check_out FROM school_enrollment WHERE id=1").Scan(&in, &out))
	require.Equal(t, "2099-01-01T15:05:00Z", in)
	require.Equal(t, "2099-01-01T17:05:00Z", out)
}

func TestHiddenTasksPreserveEnrollmentAndBlockNewClaims(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: dir, DSN: filepath.Join(dir, "school.db")}
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))
	s, err := Open(ctx, base)
	require.NoError(t, err)
	teacher, err := base.CreateUser(ctx, &store.User{Username: "teacher", Role: store.RoleUser})
	require.NoError(t, err)
	student, err := base.CreateUser(ctx, &store.User{Username: "student", Role: store.RoleUser})
	require.NoError(t, err)
	other, err := base.CreateUser(ctx, &store.User{Username: "other", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO school_profile(user_id,role,class_name) VALUES (?,'student',''),(?,'student','')", student.ID, other.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes)
		VALUES (1,?,'活动','','','2099-01-02T00:00:00Z','2099-01-01T00:00:00Z',10,60)`, teacher.ID)
	require.NoError(t, err)
	studentActor := school.Actor{ID: student.ID, Role: "student"}
	require.NoError(t, s.Claim(ctx, studentActor, 1, []byte("signature")))
	require.ErrorIs(t, s.SetTaskHidden(ctx, studentActor, 1, true), school.ErrForbidden)
	require.NoError(t, s.SetTaskHidden(ctx, school.Actor{ID: teacher.ID, Role: "teacher"}, 1, true))
	tasks, err := s.Tasks(ctx, studentActor)
	require.NoError(t, err)
	require.Empty(t, tasks)
	require.ErrorIs(t, s.Claim(ctx, school.Actor{ID: other.ID, Role: "student"}, 1, []byte("signature")), school.ErrConflict)
	enrollments, err := s.Enrollments(ctx, studentActor, false)
	require.NoError(t, err)
	require.Len(t, enrollments, 1)
	_, err = s.Submit(ctx, studentActor, enrollments[0].ID, "完成", nil)
	require.NoError(t, err)
	teacherActor := school.Actor{ID: teacher.ID, Role: "teacher"}
	require.NoError(t, s.Review(ctx, teacherActor, enrollments[0].ID, true, 60, ""))
	records, err := s.HoursRecords(ctx, teacherActor, true)
	require.NoError(t, err)
	require.Equal(t, "2099-01-02T00:00:00Z", records[0].CheckIn)
	require.Equal(t, "2099-01-02T01:00:00Z", records[0].CheckOut)
	require.ErrorIs(t, s.SetAttendance(ctx, studentActor, enrollments[0].ID, "2099-01-02T00:00:00Z", "2099-01-02T01:00:00Z"), school.ErrForbidden)
	require.NoError(t, s.SetAttendance(ctx, teacherActor, enrollments[0].ID, "2099-01-02T01:00:00Z", "2099-01-02T02:00:00Z"))
	_, err = s.db.ExecContext(ctx, "UPDATE school_task SET starts_at='2099-01-02T03:00:00Z' WHERE id=1")
	require.NoError(t, err)
	records, err = s.HoursRecords(ctx, teacherActor, true)
	require.NoError(t, err)
	require.Equal(t, "2099-01-02T01:00:00Z", records[0].CheckIn)
	require.Equal(t, "2099-01-02T02:00:00Z", records[0].CheckOut)
	require.ErrorIs(t, s.SetAttendanceBatch(ctx, teacherActor, []int32{enrollments[0].ID, 999999}, "2099-01-02T04:00:00Z", "2099-01-02T05:00:00Z"), school.ErrConflict)
	records, err = s.HoursRecords(ctx, teacherActor, true)
	require.NoError(t, err)
	require.Equal(t, "2099-01-02T01:00:00Z", records[0].CheckIn)
	require.NoError(t, s.SetAttendanceBatch(ctx, teacherActor, []int32{enrollments[0].ID}, "2099-01-02T04:00:00Z", "2099-01-02T05:00:00Z"))
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_hours_export
		(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json,state,changed_at)
		VALUES (1,'2099-01-02','2099-01-02','教师','教师',?,?,1,1,10,'[]','pending',?)`, teacher.ID, now(), now())
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO school_hours_export_item VALUES (1,?,1)", enrollments[0].ID)
	require.NoError(t, err)
	require.ErrorIs(t, s.AdjustHours(ctx, studentActor, enrollments[0].ID, records[0].ReviewRevision, 120, ""), school.ErrForbidden)
	records, err = s.HoursRecords(ctx, teacherActor, true)
	require.NoError(t, err)
	require.NoError(t, s.AdjustHours(ctx, teacherActor, enrollments[0].ID, records[0].ReviewRevision, 120, ""))
	var state, invalidated string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT state,invalidated_at FROM school_hours_export WHERE id=1").Scan(&state, &invalidated))
	require.Equal(t, "restored", state)
	require.NotEmpty(t, invalidated)
	var active int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT active FROM school_hours_export_item WHERE export_id=1").Scan(&active))
	require.Zero(t, active)
	require.ErrorIs(t, s.AdjustHours(ctx, teacherActor, enrollments[0].ID, records[0].ReviewRevision, 180, ""), school.ErrConflict)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_hours_export
		(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json,state,changed_at)
		VALUES (2,'2099-01-02','2099-01-02','教师','教师',?,?,1,1,20,'[]','archived',?)`, teacher.ID, now(), now())
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO school_hours_export_item VALUES (2,?,1)", enrollments[0].ID)
	require.NoError(t, err)
	require.ErrorIs(t, s.AdjustHours(ctx, teacherActor, enrollments[0].ID, records[0].ReviewRevision+1, 180, "补充服务"), school.ErrForbidden)
	require.NoError(t, s.AdjustHours(ctx, school.Actor{ID: teacher.ID, Role: "admin"}, enrollments[0].ID, records[0].ReviewRevision+1, 180, "补充服务"))
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT state,invalidated_at FROM school_hours_export WHERE id=2").Scan(&state, &invalidated))
	require.Equal(t, "archived", state)
	require.NotEmpty(t, invalidated)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT active FROM school_hours_export_item WHERE export_id=2").Scan(&active))
	require.Equal(t, 1, active)
	var count int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit_adjustment WHERE enrollment_id=?", enrollments[0].ID).Scan(&count))
	require.Equal(t, 2, count)
	require.NoError(t, s.SetTaskHidden(ctx, school.Actor{Role: "admin"}, 1, false))
	require.NoError(t, s.Claim(ctx, school.Actor{ID: other.ID, Role: "student"}, 1, []byte("signature")))
	_, err = s.db.ExecContext(ctx, "UPDATE school_enrollment SET status='returned',review_reason='补充证明' WHERE task_id=1 AND student_id=?", other.ID)
	require.NoError(t, err)
	batch := school.DirectHoursBatch{TaskID: 1, Entries: []school.DirectHoursEntry{{StudentID: other.ID, Minutes: 120, Choice: "replace", ExpectedStatus: "returned"}}}
	require.ErrorIs(t, s.EnterHours(ctx, studentActor, batch), school.ErrForbidden)
	batch.Entries[0].Choice = "skip"
	require.NoError(t, s.EnterHours(ctx, teacherActor, batch))
	skipped, err := s.Enrollments(ctx, school.Actor{ID: other.ID, Role: "student"}, false)
	require.NoError(t, err)
	require.Equal(t, "returned", skipped[0].Status)
	require.Equal(t, "补充证明", skipped[0].Reason)
	batch.Entries[0].Choice = "replace"
	batch.Entries[0].ExpectedStatus = "submitted"
	require.ErrorIs(t, s.EnterHours(ctx, teacherActor, batch), school.ErrInvalid)
	batch.Entries[0].ExpectedStatus = "returned"
	require.NoError(t, s.EnterHours(ctx, teacherActor, batch))
	otherRecords, err := s.Enrollments(ctx, school.Actor{ID: other.ID, Role: "student"}, false)
	require.NoError(t, err)
	require.Len(t, otherRecords, 1)
	require.Equal(t, "approved", otherRecords[0].Status)
	require.Empty(t, otherRecords[0].Reason)
	require.Equal(t, int32(120), otherRecords[0].AwardedMinutes)
	require.False(t, otherRecords[0].NeedsSignature)
	require.Error(t, s.EnterHours(ctx, teacherActor, batch))
	newBatch := school.DirectHoursBatch{Title: "历史活动", Description: "活动说明", StartsAt: "2026-01-01T00:00:00Z", EstimatedMinutes: 60,
		Entries: []school.DirectHoursEntry{{StudentID: other.ID, Minutes: 60}}}
	invalidBatch := newBatch
	invalidBatch.Entries = append(append([]school.DirectHoursEntry(nil), newBatch.Entries...), school.DirectHoursEntry{StudentID: -1, Minutes: 60})
	require.ErrorIs(t, s.EnterHours(ctx, teacherActor, invalidBatch), school.ErrInvalid)
	var rolledBack int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_task WHERE title='历史活动'").Scan(&rolledBack))
	require.Zero(t, rolledBack)
	require.NoError(t, s.EnterHours(ctx, teacherActor, newBatch))
	otherRecords, err = s.Enrollments(ctx, school.Actor{ID: other.ID, Role: "student"}, false)
	require.NoError(t, err)
	require.Len(t, otherRecords, 2)
	require.True(t, otherRecords[0].NeedsSignature)
	monthStart := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	monthly, err := s.MonthlyAttendance(ctx, teacherActor, monthStart, monthStart.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Len(t, monthly, 1)
	require.Empty(t, monthly[0].Signature)
	require.ErrorIs(t, s.SignEnrollment(ctx, studentActor, otherRecords[0].ID, []byte("sig")), school.ErrConflict)
	require.NoError(t, s.SignEnrollment(ctx, school.Actor{ID: other.ID, Role: "student"}, otherRecords[0].ID, []byte("sig")))
	monthly, err = s.MonthlyAttendance(ctx, teacherActor, monthStart, monthStart.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Equal(t, []byte("sig"), monthly[0].Signature)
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
	require.ErrorIs(t, s.RevokeReview(ctx, who, 1, 0), school.ErrForbidden)
	who.Role = "admin"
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
