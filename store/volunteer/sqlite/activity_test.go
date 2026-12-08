package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

func TestActivityInvitationApprovalPrivacyAndHistoricalReclaim(t *testing.T) {
	s, base, admin, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes)
		VALUES(1,?,'邀请活动','活动安排','书院','2099-01-02T00:00:00Z','2099-01-01T00:00:00Z',10,60)`, teacher.ID)
	require.NoError(t, err)
	hash := strings.Repeat("a", 64)
	_, err = s.CreateActivityInvitation(ctx, student, 1, hash, time.Now().Add(time.Hour))
	require.ErrorIs(t, err, school.ErrForbidden)
	_, err = s.CreateActivityInvitation(ctx, teacher, 1, hash, time.Now().Add(time.Hour))
	require.NoError(t, err)
	form, err := s.InvitationForm(ctx, hash)
	require.NoError(t, err)
	require.Equal(t, "邀请活动", form.Activity.Title)
	input := school.InvitationSubmission{Name: "其他参与者", StudentNumber: "0012345678", VolunteerNumber: "0000123456", Phone: "13800138000", CheckIn: "2099-01-02T00:00:00Z", CheckOut: "2099-01-02T01:05:00Z", Minutes: 65, Signature: []byte("signature")}
	var usersBefore, usersAfter, credits int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user").Scan(&usersBefore))
	id, err := s.SubmitInvitation(ctx, hash, input)
	require.NoError(t, err)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user").Scan(&usersAfter))
	require.Equal(t, usersBefore, usersAfter, "public submissions must not create accounts")
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit").Scan(&credits))
	require.Zero(t, credits)
	_, err = s.SubmitInvitation(ctx, hash, input)
	require.Error(t, err, "duplicate submissions must not be recorded")
	detail, err := s.ActivityDetail(ctx, teacher, 1)
	require.NoError(t, err)
	require.Len(t, detail.Records, 1)
	require.Equal(t, "pending", detail.Records[0].Status)
	require.True(t, detail.Records[0].CanReview)
	require.Nil(t, detail.Records[0].Match)
	pending, err := s.PendingActivityInvitations(ctx, teacher)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.Len(t, pending[0].Records, 1)
	pending, err = s.PendingActivityInvitations(ctx, school.Actor{ID: 9999, Role: "teacher"})
	require.NoError(t, err)
	require.Empty(t, pending)
	_, err = s.PendingActivityInvitations(ctx, student)
	require.ErrorIs(t, err, school.ErrForbidden)
	private, err := s.ActivityDetail(ctx, student, 1)
	require.NoError(t, err)
	require.Empty(t, private.Records)
	require.False(t, private.CanViewRoster)
	_, err = s.ParticipantSignature(ctx, student, 1, "invitation", id)
	require.ErrorIs(t, err, school.ErrForbidden)
	_, err = s.ParticipantSignature(ctx, teacher, 2, "invitation", id)
	require.ErrorIs(t, err, school.ErrForbidden)
	signature, err := s.ParticipantSignature(ctx, admin, 1, "invitation", id)
	require.NoError(t, err)
	require.Equal(t, input.Signature, signature)
	todos, err := s.TodoItems(ctx, teacher)
	require.NoError(t, err)
	require.NotEmpty(t, todos)
	require.Equal(t, "activity", todos[0].Kind)
	require.EqualValues(t, 1, todos[0].Entries[0].TaskID)
	review := school.InvitationReview{Approve: true, CheckIn: input.CheckIn, CheckOut: input.CheckOut, Minutes: input.Minutes}
	require.ErrorIs(t, s.ReviewInvitation(ctx, student, 1, id, review), school.ErrForbidden)
	require.NoError(t, s.ReviewInvitation(ctx, teacher, 1, id, review))
	pending, err = s.PendingActivityInvitations(ctx, teacher)
	require.NoError(t, err)
	require.Empty(t, pending)
	require.ErrorIs(t, s.ReviewInvitation(ctx, teacher, 1, id, review), school.ErrConflict)
	detail, err = s.ActivityDetail(ctx, admin, 1)
	require.NoError(t, err)
	require.Len(t, detail.Records, 1)
	row := detail.Records[0]
	require.Equal(t, "enrollment", row.Kind)
	require.Equal(t, "approved", row.Status)
	require.Equal(t, input.StudentNumber, row.StudentNumber)
	require.EqualValues(t, 65, row.Minutes)
	u, err := base.GetUser(ctx, &store.FindUser{ID: &row.StudentID})
	require.NoError(t, err)
	require.Equal(t, store.Archived, u.RowStatus)
	require.Empty(t, u.PasswordHash, "external archives cannot log in")
	month := time.Date(2099, 1, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	attendance, err := s.MonthlyAttendance(ctx, teacher, month, month.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Len(t, attendance, 1)
	require.Equal(t, input.StudentNumber, attendance[0].StudentNumber)
	require.Equal(t, input.Signature, attendance[0].Signature)
	require.NoError(t, s.Register(ctx, school.Registration{Username: input.StudentNumber, Name: input.Name, VolunteerNumber: input.VolunteerNumber, Phone: input.Phone, Hash: "registered-password-hash"}))
	registrations, err := s.Registrations(ctx, admin)
	require.NoError(t, err)
	require.Len(t, registrations, 1)
	require.NoError(t, s.ReviewRegistration(ctx, admin, registrations[0].ID, true, ""))
	u, err = base.GetUser(ctx, &store.FindUser{Username: &input.StudentNumber})
	require.NoError(t, err)
	require.Equal(t, input.StudentNumber, u.Username)
	require.Equal(t, store.Normal, u.RowStatus)
	private, err = s.ActivityDetail(ctx, school.Actor{ID: row.StudentID, Role: "student"}, 1)
	require.NoError(t, err)
	require.Len(t, private.Records, 1)
	require.Equal(t, row.ID, private.Records[0].ID)
	todos, err = s.TodoItems(ctx, teacher)
	require.NoError(t, err)
	require.Empty(t, todos)
}

func TestInvitationRepeatIdentityConfirmationAndLinkLifecycle(t *testing.T) {
	s, admin, teacher, student, taskID := repeatedActivity(t)
	ctx := t.Context()
	require.NoError(t, s.BindVolunteerNumber(ctx, student, "V123"))
	hash := strings.Repeat("b", 64)
	_, err := s.CreateActivityInvitation(ctx, admin, taskID, hash, time.Now().Add(time.Hour))
	require.NoError(t, err)
	input := school.InvitationSubmission{Name: "手动填写姓名", StudentNumber: "delegate", VolunteerNumber: "V123", Phone: "13800138000", CheckIn: "2099-11-05T01:00:00Z", CheckOut: "2099-11-05T02:00:00Z", Minutes: 60, Signature: []byte("signature")}
	id, err := s.SubmitInvitation(ctx, hash, input)
	require.NoError(t, err)
	review := school.InvitationReview{Approve: true, CheckIn: input.CheckIn, CheckOut: input.CheckOut, Minutes: 60}
	require.Error(t, s.ReviewInvitation(ctx, teacher, taskID, id, review), "existing profiles require explicit confirmation")
	review.StudentID = student.ID
	require.NoError(t, s.ReviewInvitation(ctx, teacher, taskID, id, review))
	input.CheckIn, input.CheckOut = "2099-11-05T02:00:00Z", "2099-11-05T03:00:00Z"
	id, err = s.SubmitInvitation(ctx, hash, input)
	require.NoError(t, err, "adjacent same-day visits are allowed")
	review.CheckIn, review.CheckOut = input.CheckIn, input.CheckOut
	require.NoError(t, s.ReviewInvitation(ctx, admin, taskID, id, review))
	input.CheckIn, input.CheckOut = "2099-11-05T02:30:00Z", "2099-11-05T03:30:00Z"
	_, err = s.SubmitInvitation(ctx, hash, input)
	require.Error(t, err, "overlapping visits must be rejected")
	input.CheckIn, input.CheckOut = "2099-11-05T03:00:00Z", "2099-11-05T04:00:00Z"
	input.StudentNumber = "different-id"
	id, err = s.SubmitInvitation(ctx, hash, input)
	require.NoError(t, err)
	review.CheckIn, review.CheckOut = input.CheckIn, input.CheckOut
	require.Error(t, s.ReviewInvitation(ctx, admin, taskID, id, review), "conflicting student/volunteer IDs must not link")
	require.NoError(t, s.ReviewInvitation(ctx, teacher, taskID, id, school.InvitationReview{}))
	_, err = s.CreateActivityInvitation(ctx, teacher, taskID, strings.Repeat("c", 64), time.Now().Add(time.Hour))
	require.NoError(t, err)
	_, err = s.InvitationForm(ctx, hash)
	require.Error(t, err, "regenerated links revoke older tokens")
	require.NoError(t, s.CloseActivityInvitation(ctx, admin, taskID))
	_, err = s.InvitationForm(ctx, strings.Repeat("c", 64))
	require.Error(t, err)
	_, err = s.CreateActivityInvitation(ctx, teacher, taskID, strings.Repeat("d", 64), time.Now().Add(-time.Minute))
	require.Error(t, err)
}

func TestInvitationRejectsIncompleteOrInconsistentInformation(t *testing.T) {
	s, _, teacher, _, taskID := repeatedActivity(t)
	ctx := t.Context()
	hash := strings.Repeat("e", 64)
	_, err := s.CreateActivityInvitation(ctx, teacher, taskID, hash, time.Now().Add(time.Hour))
	require.NoError(t, err)
	valid := school.InvitationSubmission{Name: "新参与者", StudentNumber: "0000000011", VolunteerNumber: "0000000022", Phone: "13800138000", CheckIn: "2099-11-05T15:00:00Z", CheckOut: "2099-11-05T17:05:00Z", Minutes: 125, Signature: []byte("signature")}
	for _, change := range []func(*school.InvitationSubmission){
		func(input *school.InvitationSubmission) { input.Name = " " },
		func(input *school.InvitationSubmission) { input.StudentNumber = "" },
		func(input *school.InvitationSubmission) { input.VolunteerNumber = "" },
		func(input *school.InvitationSubmission) { input.Phone = "123" },
		func(input *school.InvitationSubmission) { input.Signature = nil },
		func(input *school.InvitationSubmission) { input.Minutes = 120 },
		func(input *school.InvitationSubmission) { input.CheckOut = "2099-11-05T14:00:00Z" },
		func(input *school.InvitationSubmission) { input.CheckOut = "2099-11-06T17:05:00Z" },
		func(input *school.InvitationSubmission) { input.CheckIn = "2099-10-05T15:00:00Z" },
	} {
		input := valid
		change(&input)
		_, err := s.SubmitInvitation(ctx, hash, input)
		require.Error(t, err)
	}
	_, err = s.SubmitInvitation(ctx, hash, valid)
	require.NoError(t, err, "minute-accurate next-day participation is valid")
	_, err = s.db.ExecContext(ctx, "UPDATE school_activity_invitation SET expires_at='2000-01-01T00:00:00Z' WHERE token_hash=?", hash)
	require.NoError(t, err)
	_, err = s.InvitationForm(ctx, hash)
	require.Error(t, err)
	_, err = s.SubmitInvitation(ctx, hash, valid)
	require.Error(t, err)
}
