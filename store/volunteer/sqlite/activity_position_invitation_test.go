package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestPositionInvitationReservesAndAssignsSlot(t *testing.T) {
	s, _, admin, teacher, _ := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2030, 5, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	window := func(hours int) string { return start.Add(time.Duration(hours) * time.Hour).UTC().Format(time.RFC3339) }
	task := school.Task{
		Title:            "岗位邀请活动",
		Description:      "岗位邀请说明",
		Location:         "书院",
		StartsAt:         window(0),
		Deadline:         start.Add(-time.Hour).Format(time.RFC3339),
		PositionsEnabled: true,
		Positions: []school.TaskPosition{
			{Name: "上午", StartsAt: window(0), EndsAt: window(2), Capacity: 1},
			{Name: "下午", StartsAt: window(4), EndsAt: window(6), Capacity: 2},
		},
	}
	_, err := s.SaveTask(ctx, teacher, task, nil, nil)
	require.NoError(t, err)
	var taskID int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
	saved := findTask(t, s, teacher, taskID)
	morning, afternoon := positionByName(t, saved, "上午"), positionByName(t, saved, "下午")

	hash := strings.Repeat("p", 64)
	_, err = s.CreateActivityInvitation(ctx, teacher, taskID, hash, time.Now().Add(time.Hour))
	require.NoError(t, err)
	form, err := s.InvitationForm(ctx, hash)
	require.NoError(t, err)
	require.True(t, form.Activity.PositionsEnabled)
	require.Len(t, form.Activity.Positions, 2)
	require.EqualValues(t, 0, form.Activity.Positions[0].Claimed)

	first := school.InvitationSubmission{Name: "岗位甲", StudentNumber: "P0001", VolunteerNumber: "V0001", Phone: "13800138001", CheckIn: window(0), CheckOut: window(2), Minutes: 120, Signature: []byte("signature")}
	_, err = s.SubmitInvitation(ctx, hash, first)
	require.ErrorContains(t, err, "请选择岗位")
	first.PositionID = morning.ID
	firstID, err := s.SubmitInvitation(ctx, hash, first)
	require.NoError(t, err)
	form, err = s.InvitationForm(ctx, hash)
	require.NoError(t, err)
	require.EqualValues(t, 1, form.Activity.Positions[0].Claimed, "pending applications reserve the slot")
	withoutMorning := saved
	withoutMorning.Positions = []school.TaskPosition{afternoon}
	_, err = s.SaveTask(ctx, teacher, withoutMorning, nil, nil)
	require.ErrorContains(t, err, "未审核的邀请报名")

	second := school.InvitationSubmission{PositionID: morning.ID, Name: "岗位乙", StudentNumber: "P0002", VolunteerNumber: "V0002", Phone: "13800138002", CheckIn: window(0), CheckOut: window(2), Minutes: 120, Signature: []byte("signature")}
	_, err = s.SubmitInvitation(ctx, hash, second)
	require.ErrorContains(t, err, "名额已满")
	second.PositionID = afternoon.ID
	second.StudentNumber, second.VolunteerNumber, second.Phone = "P0003", "V0003", "13800138003"
	_, err = s.SubmitInvitation(ctx, hash, second)
	require.NoError(t, err)

	require.NoError(t, s.ReviewInvitation(ctx, teacher, taskID, firstID, school.InvitationReview{Approve: true, CheckIn: window(5), CheckOut: window(6), Minutes: 60}))
	var positionID, minutes int32
	var checkIn, checkOut string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT e.position_id,c.minutes,e.check_in,e.check_out FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id WHERE e.task_id=? AND e.student_id=(SELECT id FROM user WHERE nickname='岗位甲')", taskID).
		Scan(&positionID, &minutes, &checkIn, &checkOut))
	require.Equal(t, morning.ID, positionID)
	require.EqualValues(t, 120, minutes)
	require.Equal(t, morning.StartsAt, checkIn)
	require.Equal(t, morning.EndsAt, checkOut)

	detail, err := s.ActivityDetail(ctx, admin, taskID)
	require.NoError(t, err)
	require.Len(t, detail.Records, 2)
	for _, record := range detail.Records {
		if record.Kind == "enrollment" {
			require.Equal(t, "上午", record.Position)
		}
	}
}
