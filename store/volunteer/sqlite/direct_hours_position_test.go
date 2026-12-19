package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestDirectImportRequiresAndStoresPosition(t *testing.T) {
	s, _, _, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2030, 5, 1, 1, 0, 0, 0, time.UTC)
	window := func(hours int) string { return start.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	_, err := s.SaveTask(ctx, teacher, school.Task{
		Title: "岗位录入", Description: "岗位录入说明", Location: "书院",
		StartsAt: window(0), Deadline: window(24), PositionsEnabled: true,
		Positions: []school.TaskPosition{
			{Name: "上午", StartsAt: window(0), EndsAt: window(2), Capacity: 5},
			{Name: "下午", StartsAt: window(4), EndsAt: window(6), Capacity: 5},
		},
	}, nil, nil)
	require.NoError(t, err)
	var taskID int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
	task := findTask(t, s, teacher, taskID)
	morning := positionByName(t, task, "上午")
	afternoon := positionByName(t, task, "下午")

	batch := school.DirectHoursBatch{TaskID: taskID, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 120}}}
	result, err := s.ImportHours(ctx, teacher, batch)
	require.NoError(t, err)
	require.Contains(t, result.Failed[student.ID], "请选择岗位")
	batch.Entries[0].PositionID = 9999
	result, err = s.ImportHours(ctx, teacher, batch)
	require.NoError(t, err)
	require.Contains(t, result.Failed[student.ID], "所选岗位无效")

	batch.Entries[0].PositionID = morning.ID
	result, err = s.ImportHours(ctx, teacher, batch)
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.Equal(t, []int32{student.ID}, result.Imported)
	var id, positionID, revision int32
	var checkIn, checkOut string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id,position_id,review_revision,check_in,check_out FROM school_enrollment WHERE task_id=?", taskID).
		Scan(&id, &positionID, &revision, &checkIn, &checkOut))
	require.Equal(t, morning.ID, positionID)
	require.Equal(t, morning.StartsAt, checkIn)
	require.Equal(t, morning.EndsAt, checkOut)

	batch.Entries[0] = school.DirectHoursEntry{
		StudentID: student.ID, PositionID: afternoon.ID, Minutes: 120, Revision: revision,
		Choice: "replace", ExpectedStatus: "approved", CheckIn: afternoon.StartsAt, CheckOut: afternoon.EndsAt,
	}
	result, err = s.ImportHours(ctx, teacher, batch)
	require.NoError(t, err)
	require.Empty(t, result.Failed)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT position_id FROM school_enrollment WHERE id=?", id).Scan(&positionID))
	require.Equal(t, afternoon.ID, positionID)
	var records int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_enrollment WHERE task_id=?", taskID).Scan(&records))
	require.Equal(t, 1, records)

	withoutPositions := school.DirectHoursBatch{
		Title: "无岗位", Description: "无岗位说明", StartsAt: window(0), EstimatedMinutes: 60,
		Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60, PositionID: morning.ID}},
	}
	result, err = s.ImportHours(ctx, teacher, withoutPositions)
	require.NoError(t, err)
	require.Contains(t, result.Failed[student.ID], "未开启岗位")
}
