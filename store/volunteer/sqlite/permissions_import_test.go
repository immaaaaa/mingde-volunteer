package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
)

func schoolChangesFixture(t *testing.T) (*Store, *store.Store, school.Actor, school.Actor, school.Actor) {
	t.Helper()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: t.TempDir()}
	p.DSN = filepath.Join(p.Data, "test.db")
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(t.Context()))
	s, err := Open(t.Context(), base)
	require.NoError(t, err)
	create := func(name, role string) school.Actor {
		userRole := store.RoleUser
		if role == "admin" {
			userRole = store.RoleAdmin
		}
		u, err := base.CreateUser(t.Context(), &store.User{Username: name, Nickname: name, Role: userRole})
		require.NoError(t, err)
		if role != "admin" {
			_, err = s.db.ExecContext(t.Context(), "INSERT INTO school_profile(user_id,role,phone) VALUES (?,?, '13800138000')", u.ID, role)
			require.NoError(t, err)
		}
		a, err := s.Actor(t.Context(), school.Account{ID: u.ID, Username: name, Admin: role == "admin"})
		require.NoError(t, err)
		return a
	}
	return s, base, create("root", "admin"), create("teacher", "teacher"), create("delegate", "student")
}

func TestOriginalAdministratorAndRoleSwitch(t *testing.T) {
	s, base, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	require.NoError(t, s.ManageAccount(ctx, root, teacher.ID, true))
	other := school.Actor{ID: teacher.ID, Role: "admin"}
	require.ErrorIs(t, s.ManageAccount(ctx, other, root.ID, false), school.ErrForbidden)
	require.ErrorIs(t, s.ChangeRole(ctx, other, root.ID, "revoke-admin"), school.ErrForbidden)
	require.ErrorIs(t, s.ChangeRole(ctx, other, student.ID, "revoke-admin"), school.ErrForbidden)
	require.NoError(t, s.SwitchRole(ctx, other, "teacher"))
	actor, err := s.Actor(ctx, school.Account{ID: teacher.ID, Admin: true})
	require.NoError(t, err)
	require.Equal(t, "teacher", actor.Role)
	require.ErrorIs(t, s.SwitchRole(ctx, student, "admin"), school.ErrForbidden)
	require.NoError(t, s.ChangeRole(ctx, root, teacher.ID, "revoke-admin"))
	user, err := base.GetUser(ctx, &store.FindUser{ID: &teacher.ID})
	require.NoError(t, err)
	require.Equal(t, store.RoleUser, user.Role)
	identity, err := s.Identity(ctx, other)
	require.NoError(t, err)
	require.Equal(t, []string{"teacher"}, identity.Roles)
}

func TestDelegatedImportsRequireStaffReviewAndAllowPartialSuccess(t *testing.T) {
	s, _, root, teacher, delegate := schoolChangesFixture(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes,reviewer_student_id)
 VALUES (1,?,'任务','说明','书院','2099-01-02T00:00:00Z','2099-01-01T00:00:00Z',10,60,?)`, teacher.ID, delegate.ID)
	require.NoError(t, err)
	batch := school.DirectHoursBatch{TaskID: 1, Entries: []school.DirectHoursEntry{{StudentID: delegate.ID, Minutes: 125}, {StudentID: 99999, Minutes: 60}}}
	result, err := s.ImportHours(ctx, delegate, batch)
	require.NoError(t, err)
	require.Equal(t, []int32{delegate.ID}, result.Imported)
	require.Contains(t, result.Failed, int32(99999))
	var id int32
	var state string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id,status FROM school_enrollment WHERE student_id=?", delegate.ID).Scan(&id, &state))
	require.Equal(t, "submitted", state)
	var credits int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit").Scan(&credits))
	require.Zero(t, credits)
	require.ErrorIs(t, s.Review(ctx, delegate, id, true, 125, ""), school.ErrForbidden)
	require.NoError(t, s.Review(ctx, teacher, id, true, 125, ""))
	var minutes int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", id).Scan(&minutes))
	require.Equal(t, 125, minutes)
	require.ErrorIs(t, s.EnterHours(ctx, delegate, school.DirectHoursBatch{TaskID: 999, Entries: batch.Entries[:1]}), school.ErrForbidden)
	// Administrators may edit and delete another publisher's activity.
	tasks, err := s.Tasks(ctx, root)
	require.NoError(t, err)
	require.True(t, tasks[0].CanEdit)
	task := tasks[0]
	task.Description = "管理员修改"
	_, err = s.SaveTask(ctx, root, task, nil, nil)
	require.NoError(t, err)
	require.NoError(t, s.DeleteTask(ctx, root, 1))
}

func TestDeletedAccountReleasesUsernameAndNumber(t *testing.T) {
	s, base, root, _, student := schoolChangesFixture(t)
	ctx := t.Context()
	require.NoError(t, s.BindVolunteerNumber(ctx, student, "000001"))
	require.NoError(t, s.EnterHours(ctx, root, school.DirectHoursBatch{Title: "历史", Description: "保留历史", StartsAt: "2099-01-02T00:00:00Z", EstimatedMinutes: 60, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60}}}))
	require.NoError(t, s.ManageAccount(ctx, root, student.ID, false))
	records, err := s.HoursRecords(ctx, root, true)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "000001", records[0].VolunteerNumber)
	require.Equal(t, "delegate", records[0].StudentUsername)

	replacement, err := base.CreateUser(ctx, &store.User{Username: "delegate", Role: store.RoleUser})
	require.NoError(t, err)
	require.NotEqual(t, student.ID, replacement.ID)
	require.NoError(t, s.Register(ctx, school.Registration{Username: "replacement", Name: "新学生", VolunteerNumber: "000001", Phone: "13800138001"}))
}

func TestAttendanceRecalculatesExactMinutes(t *testing.T) {
	s, _, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	require.NoError(t, s.EnterHours(ctx, teacher, school.DirectHoursBatch{Title: "补录", Description: "说明", StartsAt: "2099-01-02T00:00:00Z", EstimatedMinutes: 60, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60}}}))
	var id int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment").Scan(&id))
	require.NoError(t, s.SetAttendance(ctx, root, id, "2099-01-02T00:00:00Z", "2099-01-02T02:05:00Z"))
	var minutes int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", id).Scan(&minutes))
	require.EqualValues(t, 125, minutes)
	require.ErrorIs(t, s.SetAttendance(ctx, root, id, "2099-01-02T00:00:00Z", "2099-01-03T00:05:00Z"), school.ErrInvalid)
	require.ErrorIs(t, s.SetAttendance(ctx, root, id, "2099-01-02T00:00:00Z", "2099-01-01T23:55:00Z"), school.ErrInvalid)
}

func TestExportWitnessBelongsToActivityPublisher(t *testing.T) {
	s, _, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	require.NoError(t, s.BindVolunteerNumber(ctx, student, "000001"))
	batch := school.DirectHoursBatch{Title: "管理员活动", Description: "说明", StartsAt: "2099-01-02T00:00:00Z", EstimatedMinutes: 60, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60}}}
	require.NoError(t, s.EnterHours(ctx, root, batch))
	batch.Title = "教师活动"
	require.NoError(t, s.EnterHours(ctx, teacher, batch))
	require.NoError(t, s.ManageAccount(ctx, root, teacher.ID, true))

	tx, err := s.db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	start := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	credits, err := exportableHours(ctx, tx, school.HoursExportScope{Start: start, End: start.AddDate(0, 1, 0)})
	require.NoError(t, err)
	require.Len(t, credits, 2)
	require.Equal(t, "李伯威", credits[0].ProofBy)
	require.Equal(t, "teacher", credits[1].ProofBy)
}
