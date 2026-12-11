package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func repeatedActivity(t *testing.T) (*Store, school.Actor, school.Actor, school.Actor, int32) {
	t.Helper()
	s, _, admin, teacher, student := schoolChangesFixture(t)
	task := school.Task{Title: "每周值班", Description: "值班安排", Location: "书院", Deadline: "2099-12-31T10:00:00Z", Capacity: 1, EstimatedMinutes: 60, AllowRepeat: true, ParticipationStart: "2099-11-01", ParticipationEnd: "2099-12-31"}
	_, err := s.SaveTask(t.Context(), teacher, task, nil, nil)
	require.NoError(t, err)
	tasks, err := s.Tasks(t.Context(), admin)
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.True(t, tasks[0].AllowRepeat)
	require.Equal(t, "2099-10-31T16:00:00Z", tasks[0].StartsAt)
	return s, admin, teacher, student, tasks[0].ID
}

func TestRepeatedClaimsAllowAdjacentSameDayAndRejectOverlap(t *testing.T) {
	s, admin, teacher, student, id := repeatedActivity(t)
	ctx := t.Context()
	require.ErrorIs(t, s.Claim(ctx, student, id, nil), school.ErrInvalid)
	require.NoError(t, s.Claim(ctx, student, id, []byte("signature-one"), "2099-11-05T01:00:00Z", "2099-11-05T03:00:00Z"))
	require.NoError(t, s.Claim(ctx, student, id, []byte("signature-two"), "2099-11-05T03:00:00Z", "2099-11-05T04:30:00Z"))
	require.ErrorIs(t, s.Claim(ctx, student, id, nil, "2099-11-05T02:00:00Z", "2099-11-05T03:00:00Z"), school.ErrInvalid)
	require.ErrorIs(t, s.Claim(ctx, student, id, nil, "2099-10-31T01:00:00Z", "2099-10-31T02:00:00Z"), school.ErrInvalid)
	tasks, err := s.Tasks(ctx, student)
	require.NoError(t, err)
	require.EqualValues(t, 1, tasks[0].Claimed)
	require.True(t, tasks[0].CanClaim)
	entries, err := s.Enrollments(ctx, student, false)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, entry := range entries {
		_, err := s.Submit(ctx, student, entry.ID, "完成值班", nil)
		require.NoError(t, err)
		require.NoError(t, s.Review(ctx, teacher, entry.ID, true, entry.EstimatedMinutes, ""))
	}
	approved, err := s.HoursRecords(ctx, admin, true)
	require.NoError(t, err)
	require.Len(t, approved, 2)
	require.EqualValues(t, 210, approved[0].ApprovedMinutes+approved[1].ApprovedMinutes)
	// Extending one visit into the next must fail without changing its credit.
	first := entries[1]
	require.ErrorIs(t, s.AdjustHours(ctx, teacher, first.ID, 1, 180, "", true), school.ErrInvalid)
	require.ErrorIs(t, s.SetAttendance(ctx, teacher, first.ID, "2099-11-05T01:00:00Z", "2099-11-05T04:00:00Z"), school.ErrInvalid)
	var signatures int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT signature) FROM school_enrollment WHERE task_id=?", id).Scan(&signatures))
	require.Equal(t, 2, signatures)
}

func TestRepeatRangeEditKeepsActualAttendance(t *testing.T) {
	s, admin, teacher, student, id := repeatedActivity(t)
	ctx := t.Context()
	require.NoError(t, s.Claim(ctx, student, id, []byte("signature"), "2099-11-05T01:00:00Z", "2099-11-05T02:00:00Z"))
	entries, err := s.Enrollments(ctx, student, false)
	require.NoError(t, err)
	_, err = s.Submit(ctx, student, entries[0].ID, "完成服务", nil)
	require.NoError(t, err)
	require.NoError(t, s.Review(ctx, teacher, entries[0].ID, true, 60, ""))
	before, err := s.HoursRecords(ctx, admin, true)
	require.NoError(t, err)
	tasks, err := s.Tasks(ctx, teacher)
	require.NoError(t, err)
	task := tasks[0]
	task.StartsAt = ""
	task.ParticipationStart = "2099-11-02"
	_, err = s.SaveTask(ctx, teacher, task, nil, nil)
	require.NoError(t, err)
	after, err := s.HoursRecords(ctx, admin, true)
	require.NoError(t, err)
	require.Equal(t, before, after)
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	november := time.Date(2099, 11, 1, 0, 0, 0, 0, zone)
	attendance, err := s.MonthlyAttendance(ctx, teacher, november, november.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Len(t, attendance, 1)
	require.Equal(t, "2099-11-05T01:00:00Z", attendance[0].CheckIn)
}

func TestRepeatedRequestsAndDirectEntriesExportByOccurrenceMonth(t *testing.T) {
	s, admin, teacher, student, id := repeatedActivity(t)
	ctx := t.Context()
	require.NoError(t, s.BindVolunteerNumber(ctx, student, "001"))
	batch := school.DirectHoursBatch{TaskID: id, Entries: []school.DirectHoursEntry{{Minutes: 60, CheckIn: "2099-11-05T01:00:00Z", CheckOut: "2099-11-05T02:00:00Z"}}}
	require.NoError(t, s.RequestHours(ctx, student, batch))
	batch.Entries[0].CheckIn, batch.Entries[0].CheckOut = "2099-11-05T06:00:00Z", "2099-11-05T07:00:00Z"
	require.NoError(t, s.RequestHours(ctx, student, batch))
	entries, err := s.Enrollments(ctx, teacher, false)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, entry := range entries {
		require.NoError(t, s.Review(ctx, teacher, entry.ID, true, 60, ""))
	}
	batch.Entries[0] = school.DirectHoursEntry{StudentID: student.ID, Minutes: 60, CheckIn: "2099-12-01T01:00:00Z", CheckOut: "2099-12-01T02:00:00Z"}
	require.NoError(t, s.EnterHours(ctx, teacher, batch))
	require.ErrorIs(t, s.EnterHours(ctx, teacher, batch), school.ErrInvalid)
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	november := time.Date(2099, 11, 1, 0, 0, 0, 0, zone)
	december := november.AddDate(0, 1, 0)
	for _, sample := range []struct {
		start time.Time
		count int
	}{{november, 2}, {december, 1}} {
		attendance, err := s.MonthlyAttendance(ctx, teacher, sample.start, sample.start.AddDate(0, 1, 0))
		require.NoError(t, err)
		require.Len(t, attendance, sample.count)
		tx, err := s.db.BeginTx(ctx, nil)
		require.NoError(t, err)
		credits, err := exportableHours(ctx, tx, school.HoursExportScope{Start: sample.start, End: sample.start.AddDate(0, 1, 0)})
		require.NoError(t, err)
		require.Len(t, credits, sample.count)
		require.NoError(t, tx.Rollback())
	}
	// Closing the switch preserves historical dates and prevents another claim.
	tasks, err := s.Tasks(ctx, admin)
	require.NoError(t, err)
	task := tasks[0]
	task.AllowRepeat = false
	_, err = s.SaveTask(ctx, teacher, task, nil, nil)
	require.NoError(t, err)
	require.ErrorIs(t, s.Claim(ctx, student, id, nil), school.ErrConflict)
	attendance, err := s.MonthlyAttendance(ctx, teacher, december, december.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Len(t, attendance, 1)
}
