package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

func TestTaskVisibilityRequiresPublisherOrAdministrator(t *testing.T) {
	s, admin, teacher, student, id := repeatedActivity(t)
	ctx := t.Context()
	require.ErrorIs(t, s.SetTaskHidden(ctx, school.Actor{ID: 9999, Role: "teacher"}, id, true), school.ErrForbidden)
	require.ErrorIs(t, s.SetTaskHidden(ctx, student, id, true), school.ErrForbidden)
	require.NoError(t, s.SetTaskHidden(ctx, teacher, id, true))
	require.NoError(t, s.SetTaskHidden(ctx, admin, id, false))
	require.NoError(t, s.DeleteTask(ctx, admin, id))
	require.ErrorIs(t, s.SetTaskHidden(ctx, teacher, id, false), school.ErrForbidden)
}

func TestDelegateCannotRevokeStaffOnlyEnteredHours(t *testing.T) {
	s, base, admin, teacher, delegate := schoolChangesFixture(t)
	ctx := t.Context()
	other, err := base.CreateUser(ctx, &store.User{Username: "other-student", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO school_profile(user_id,role) VALUES (?,'student')", other.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes,reviewer_student_id) VALUES(1,?,'活动','说明','书院','2099-01-02T00:00:00Z','2099-01-01T00:00:00Z',10,60,?)`, teacher.ID, delegate.ID)
	require.NoError(t, err)
	batch := school.DirectHoursBatch{TaskID: 1, Entries: []school.DirectHoursEntry{{StudentID: other.ID, Minutes: 60}}}
	require.NoError(t, s.EnterHours(ctx, delegate, batch))
	var id int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment WHERE student_id=?", other.ID).Scan(&id))
	require.NoError(t, s.Review(ctx, teacher, id, true, 60, ""))
	require.ErrorIs(t, s.RevokeReview(ctx, delegate, id, 1), school.ErrForbidden)
	require.NoError(t, s.RevokeReview(ctx, admin, id, 1))
}

func TestSupplementalSignatureInvalidatesPendingExport(t *testing.T) {
	s, _, admin, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	require.NoError(t, s.EnterHours(ctx, teacher, school.DirectHoursBatch{Title: "补录", Description: "说明", StartsAt: "2099-01-02T00:00:00Z", EstimatedMinutes: 60, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60}}}))
	var id int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment").Scan(&id))
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_hours_export(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json) VALUES(1,'2099-01-01','2099-01-31','','',?,'2099-02-01T00:00:00Z',1,1,10,'[]'); INSERT INTO school_hours_export_item VALUES(1,?,1)`, admin.ID, id)
	require.NoError(t, err)
	require.NoError(t, s.SignEnrollment(ctx, student, id, []byte("signed")))
	var state string
	var active int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT state FROM school_hours_export WHERE id=1").Scan(&state))
	require.Equal(t, "restored", state)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT active FROM school_hours_export_item WHERE export_id=1").Scan(&active))
	require.Zero(t, active)
}
