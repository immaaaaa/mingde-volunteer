package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestStudentRequestsRequirePublisherReview(t *testing.T) {
	s, _, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes)
 VALUES (1,?,'活动','说明','','2099-01-02T00:00:00Z','2099-01-01T00:00:00Z',10,60)`, teacher.ID)
	require.NoError(t, err)
	batch := school.DirectHoursBatch{TaskID: 1, Entries: []school.DirectHoursEntry{{StudentID: root.ID, Minutes: 125,
		CheckIn: "2099-01-02T00:00:00Z", CheckOut: "2099-01-02T02:05:00Z"}}}
	require.NoError(t, s.RequestHours(ctx, student, batch))
	var id, studentID, minutes, credits int32
	var state string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id,student_id,status,requested_minutes FROM school_enrollment").Scan(&id, &studentID, &state, &minutes))
	require.Equal(t, student.ID, studentID)
	require.Equal(t, "submitted", state)
	require.EqualValues(t, 125, minutes)
	queue, err := s.Enrollments(ctx, teacher, false)
	require.NoError(t, err)
	require.Len(t, queue, 1)
	require.Equal(t, id, queue[0].ID)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit").Scan(&credits))
	require.Zero(t, credits)
	require.Error(t, s.RequestHours(ctx, student, batch))
	require.ErrorIs(t, s.Review(ctx, student, id, true, 125, ""), school.ErrForbidden)
	require.ErrorIs(t, s.Review(ctx, school.Actor{ID: 9999, Role: "teacher"}, id, true, 125, ""), school.ErrForbidden)
	require.NoError(t, s.Review(ctx, teacher, id, true, 125, ""))
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", id).Scan(&minutes))
	require.EqualValues(t, 125, minutes)
	require.Error(t, s.RequestHours(ctx, student, batch))
}

func TestVolunteerNumbersCanBeChangedWithoutDuplicates(t *testing.T) {
	s, _, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	for index, actor := range []school.Actor{root, teacher, student} {
		number := []string{"1001", "1002", "1003"}[index]
		require.NoError(t, s.BindVolunteerNumber(ctx, actor, number))
		require.NoError(t, s.BindVolunteerNumber(ctx, actor, number))
	}
	require.ErrorIs(t, s.BindVolunteerNumber(ctx, student, "1002"), school.ErrInvalid)
	require.NoError(t, s.BindVolunteerNumber(ctx, student, "1004"))
	value, err := s.VolunteerNumber(ctx, student)
	require.NoError(t, err)
	require.Equal(t, "1004", value)
	require.NoError(t, s.BindVolunteerNumber(ctx, teacher, "1003"))
}

func TestResetPasswordProtectsOwnerAndRequiresAdministrator(t *testing.T) {
	s, _, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	require.ErrorIs(t, s.ResetPassword(ctx, teacher, student.ID, "hash"), school.ErrForbidden)
	require.ErrorIs(t, s.ResetPassword(ctx, root, root.ID, "hash"), school.ErrForbidden)
	require.NoError(t, s.ManageAccount(ctx, root, teacher.ID, true))
	require.ErrorIs(t, s.ResetPassword(ctx, school.Actor{ID: teacher.ID, Role: "admin"}, root.ID, "hash"), school.ErrForbidden)
	require.NoError(t, s.ResetPassword(ctx, root, student.ID, "new-hash"))
	var hash string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT password_hash FROM user WHERE id=?", student.ID).Scan(&hash))
	require.Equal(t, "new-hash", hash)
}
