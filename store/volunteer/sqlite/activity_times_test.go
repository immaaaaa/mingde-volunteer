package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestActivityTimeEditingPreservesStatusAndSignature(t *testing.T) {
	for _, state := range []string{"claimed", "submitted", "approved"} {
		t.Run(state, func(t *testing.T) {
			s, admin, teacher, student, taskID := repeatedActivity(t)
			ctx := t.Context()
			require.NoError(t, s.Claim(ctx, student, taskID, []byte("original-signature"), "2099-11-05T01:00:00Z", "2099-11-05T02:00:00Z"))
			detail, err := s.ActivityDetail(ctx, teacher, taskID)
			require.NoError(t, err)
			id := detail.Records[0].ID
			if state != "claimed" {
				_, err := s.Submit(ctx, student, id, "完成值班", nil)
				require.NoError(t, err)
			}
			if state == "approved" {
				require.NoError(t, s.Review(ctx, teacher, id, true, 60, ""))
			}
			detail, err = s.ActivityDetail(ctx, teacher, taskID)
			require.NoError(t, err)
			row := detail.Records[0]
			require.True(t, row.CanEdit)
			edit := school.ParticipantTimeEdit{CheckIn: "2099-11-05T15:30:00Z", CheckOut: "2099-11-05T17:35:00Z", Minutes: 125, ExpectedCheckIn: row.CheckIn, ExpectedCheckOut: row.CheckOut, ExpectedMinutes: row.Minutes, ExpectedStatus: row.Status}
			require.ErrorIs(t, s.EditParticipantTimes(ctx, student, taskID, "enrollment", id, edit), school.ErrForbidden)
			require.ErrorIs(t, s.EditParticipantTimes(ctx, school.Actor{ID: 9999, Role: "teacher"}, taskID, "enrollment", id, edit), school.ErrForbidden)
			invalid := edit
			invalid.Minutes = 120
			require.Error(t, s.EditParticipantTimes(ctx, teacher, taskID, "enrollment", id, invalid))
			require.NoError(t, s.EditParticipantTimes(ctx, admin, taskID, "enrollment", id, edit))
			require.ErrorIs(t, s.EditParticipantTimes(ctx, teacher, taskID, "enrollment", id, edit), school.ErrConflict)
			detail, err = s.ActivityDetail(ctx, teacher, taskID)
			require.NoError(t, err)
			require.Len(t, detail.Records, 1)
			require.Equal(t, state, detail.Records[0].Status)
			require.EqualValues(t, 125, detail.Records[0].Minutes)
			require.Equal(t, edit.CheckOut, detail.Records[0].CheckOut)
			signature, err := s.ParticipantSignature(ctx, teacher, taskID, "enrollment", id)
			require.NoError(t, err)
			require.Equal(t, []byte("original-signature"), signature)
			var credits int
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit").Scan(&credits))
			if state == "approved" {
				require.Equal(t, 1, credits)
			} else {
				require.Zero(t, credits)
			}
		})
	}
}

func TestActivityInvitationTimeEditDoesNotApproveOrAllowOverlap(t *testing.T) {
	s, admin, teacher, student, taskID := repeatedActivity(t)
	ctx := t.Context()
	hash := strings.Repeat("f", 64)
	_, err := s.CreateActivityInvitation(ctx, teacher, taskID, hash, time.Now().Add(time.Hour))
	require.NoError(t, err)
	input := school.InvitationSubmission{Name: "填写者", StudentNumber: "001111", VolunteerNumber: "002222", Phone: "13800138000", CheckIn: "2099-11-05T01:00:00Z", CheckOut: "2099-11-05T02:00:00Z", Minutes: 60, Signature: []byte("signature")}
	id, err := s.SubmitInvitation(ctx, hash, input)
	require.NoError(t, err)
	input.CheckIn, input.CheckOut = "2099-11-05T03:00:00Z", "2099-11-05T04:00:00Z"
	_, err = s.SubmitInvitation(ctx, hash, input)
	require.NoError(t, err)
	edit := school.ParticipantTimeEdit{CheckIn: "2099-11-05T02:30:00Z", CheckOut: "2099-11-05T03:30:00Z", Minutes: 60, ExpectedCheckIn: "2099-11-05T01:00:00Z", ExpectedCheckOut: "2099-11-05T02:00:00Z", ExpectedMinutes: 60, ExpectedStatus: "pending"}
	require.Error(t, s.EditParticipantTimes(ctx, teacher, taskID, "invitation", id, edit))
	edit.CheckIn, edit.CheckOut, edit.Minutes = "2099-11-05T00:00:00Z", "2099-11-05T02:05:00Z", 125
	require.ErrorIs(t, s.EditParticipantTimes(ctx, student, taskID, "invitation", id, edit), school.ErrForbidden)
	require.NoError(t, s.EditParticipantTimes(ctx, admin, taskID, "invitation", id, edit))
	pending, err := s.PendingActivityInvitations(ctx, teacher)
	require.NoError(t, err)
	require.EqualValues(t, 125, pending[0].Records[0].Minutes)
	require.Equal(t, "pending", pending[0].Records[0].Status)
	var credits int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit").Scan(&credits))
	require.Zero(t, credits)
	require.ErrorIs(t, s.EditParticipantTimes(ctx, teacher, taskID, "invitation", id, edit), school.ErrConflict)
}
