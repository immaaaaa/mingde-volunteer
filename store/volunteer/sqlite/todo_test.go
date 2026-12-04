package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

func TestTodosRespectScopeAndResolveWithoutDeletingReadReceipts(t *testing.T) {
	s, base, admin, teacher, delegate := schoolChangesFixture(t)
	ctx := t.Context()
	require.NoError(t, s.BindVolunteerNumber(ctx, delegate, "001"))
	otherUser, err := base.CreateUser(ctx, &store.User{Username: "another-student", Nickname: "另一学生", Role: store.RoleUser})
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO school_profile(user_id,role,phone,volunteer_number) VALUES(?,'student','13800138001','002')", otherUser.ID)
	require.NoError(t, err)
	other, err := s.Actor(ctx, school.Account{ID: otherUser.ID, Username: otherUser.Username})
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes,reviewer_student_id) VALUES(1,?,'待办活动','说明','书院','2099-01-02T00:00:00Z','2099-01-01T00:00:00Z',10,60,?)`, teacher.ID, delegate.ID)
	require.NoError(t, err)
	require.NoError(t, s.Claim(ctx, other, 1, []byte("signature")))
	var otherID int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment WHERE student_id=?", other.ID).Scan(&otherID))
	_, err = s.Submit(ctx, other, otherID, "完成", nil)
	require.NoError(t, err)
	require.NoError(t, s.RequestHours(ctx, delegate, school.DirectHoursBatch{TaskID: 1, Entries: []school.DirectHoursEntry{{Minutes: 60}}}))
	find := func(who school.Actor, kind string) []school.Todo {
		items, err := s.TodoItems(ctx, who)
		require.NoError(t, err)
		result := []school.Todo{}
		for _, item := range items {
			if item.Kind == kind {
				result = append(result, item)
			}
		}
		return result
	}
	teacherItems := find(teacher, "approval")
	require.Len(t, teacherItems, 1)
	require.Equal(t, 2, teacherItems[0].Count)
	require.Len(t, find(admin, "approval"), 1)
	require.Empty(t, find(school.Actor{ID: 9999, Role: "teacher"}, "approval"))
	delegateItems := find(delegate, "approval")
	require.Len(t, delegateItems, 1)
	require.Equal(t, 1, delegateItems[0].Count)
	require.Equal(t, otherID, delegateItems[0].Entries[0].EnrollmentID)
	receipt := school.TodoReceipt{Key: teacherItems[0].Key, Version: teacherItems[0].Version}
	require.NoError(t, s.MarkTodosRead(ctx, teacher, []school.TodoReceipt{receipt}))
	read, err := s.TodoReadVersions(ctx, teacher)
	require.NoError(t, err)
	require.Equal(t, receipt.Version, read[receipt.Key])
	require.Equal(t, 2, find(teacher, "approval")[0].Count)
	require.NoError(t, s.Review(ctx, teacher, otherID, false, 0, "请补材料"))
	returned := find(other, "returned")
	require.Len(t, returned, 1)
	require.Equal(t, otherID, returned[0].Entries[0].EnrollmentID)
	require.Empty(t, find(delegate, "approval"))
	next := find(teacher, "approval")
	require.Len(t, next, 1)
	require.NotEqual(t, receipt.Version, next[0].Version)
	own, err := s.Enrollments(ctx, delegate, false)
	require.NoError(t, err)
	require.Len(t, own, 1)
	require.NoError(t, s.Review(ctx, teacher, own[0].ID, false, 0, "请确认参与时间"))
	require.Len(t, find(delegate, "returned"), 1)
	require.Empty(t, find(delegate, "signature"))
	require.NoError(t, s.RequestHours(ctx, delegate, school.DirectHoursBatch{TaskID: 1, Entries: []school.DirectHoursEntry{{Minutes: 60}}}))
	require.NoError(t, s.Review(ctx, teacher, own[0].ID, true, 60, ""))
	signed := find(delegate, "signature")
	require.Len(t, signed, 1)
	require.NoError(t, s.SignEnrollment(ctx, delegate, own[0].ID, []byte("supplemental")))
	require.Empty(t, find(delegate, "signature"))
	require.Empty(t, find(teacher, "approval"))
	require.NoError(t, s.Register(ctx, school.Registration{Username: "new-student", Name: "新学生", Phone: "13800138002", VolunteerNumber: "003", Hash: "hash"}))
	require.Len(t, find(teacher, "registrations"), 1)
	require.Len(t, find(admin, "registrations"), 1)
	require.Empty(t, find(delegate, "registrations"))
}
