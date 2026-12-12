package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func findTask(t *testing.T, s *Store, who school.Actor, id int32) school.Task {
	t.Helper()
	tasks, err := s.Tasks(t.Context(), who)
	require.NoError(t, err)
	for _, task := range tasks {
		if task.ID == id {
			return task
		}
	}
	t.Fatalf("task %d not found", id)
	return school.Task{}
}

func positionByName(t *testing.T, task school.Task, name string) school.TaskPosition {
	t.Helper()
	for _, position := range task.Positions {
		if position.Name == name {
			return position
		}
	}
	t.Fatalf("position %q not found", name)
	return school.TaskPosition{}
}

func TestStudentTaskVisibilityFollowsClaimWindow(t *testing.T) {
	s, _, teacher, student, id := repeatedActivity(t)
	ctx := t.Context()
	require.False(t, findTask(t, s, student, id).Hidden)
	_, err := s.db.ExecContext(ctx, "UPDATE school_task SET deadline=? WHERE id=?", now(), id)
	require.NoError(t, err)
	require.True(t, findTask(t, s, student, id).Hidden)
	require.False(t, findTask(t, s, teacher, id).Hidden)
	_, err = s.db.ExecContext(ctx, "UPDATE school_task SET deadline='2099-12-31T10:00:00Z' WHERE id=?", id)
	require.NoError(t, err)
	require.False(t, findTask(t, s, student, id).Hidden)
	require.NoError(t, s.SetTaskHidden(ctx, teacher, id, true))
	tasks, err := s.Tasks(ctx, student)
	require.NoError(t, err)
	require.Empty(t, tasks)
}

func TestStudentTaskHiddenAfterLastPositionEnds(t *testing.T) {
	s, _, _, teacher, student := schoolChangesFixture(t)
	task := school.Task{
		Title: "slots", Description: "slots", Location: "school", Deadline: "2099-01-01T00:00:00Z", PositionsEnabled: true,
		Positions: []school.TaskPosition{{Name: "past", StartsAt: "2020-01-01T01:00:00Z", EndsAt: "2020-01-01T02:00:00Z", Capacity: 1}},
	}
	_, err := s.SaveTask(t.Context(), teacher, task, nil, nil)
	require.NoError(t, err)
	tasks, err := s.Tasks(t.Context(), student)
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.True(t, tasks[0].Hidden)
	require.False(t, tasks[0].CanClaim)
}

func TestTaskPositionsSaveClaimAndEdit(t *testing.T) {
	s, _, _, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2030, 5, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	window := func(hours int) string { return start.Add(time.Duration(hours) * time.Hour).UTC().Format(time.RFC3339) }
	task := school.Task{
		Title:            "岗位活动",
		Description:      "岗位说明",
		Location:         "书院",
		StartsAt:         window(0),
		Deadline:         start.Add(-time.Hour).Format(time.RFC3339),
		PositionsEnabled: true,
		Positions: []school.TaskPosition{
			{Name: "上午", StartsAt: window(0), EndsAt: window(2), Capacity: 5},
			{Name: "下午", StartsAt: window(4), EndsAt: window(6), Capacity: 3},
		},
	}
	_, err := s.SaveTask(ctx, teacher, task, nil, nil)
	require.NoError(t, err)
	var taskID int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
	saved := findTask(t, s, teacher, taskID)
	require.True(t, saved.PositionsEnabled)
	require.Len(t, saved.Positions, 2)
	require.Equal(t, int32(8), saved.Capacity)
	require.Equal(t, int32(120), saved.EstimatedMinutes)

	require.ErrorContains(t, s.Claim(ctx, student, taskID, []byte("signature")), "请选择岗位后报名")
	require.ErrorIs(t, s.ClaimPosition(ctx, student, taskID, 9999, []byte("signature")), school.ErrConflict)
	require.NoError(t, s.ClaimPosition(ctx, student, taskID, saved.Positions[0].ID, []byte("signature")))
	require.ErrorIs(t, s.ClaimPosition(ctx, student, taskID, saved.Positions[1].ID, []byte("signature")), school.ErrConflict)

	var enrollmentID int32
	var checkIn, checkOut string
	var requested int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id,check_in,check_out,requested_minutes FROM school_enrollment WHERE position_id=? AND student_id=?",
		saved.Positions[0].ID, student.ID).Scan(&enrollmentID, &checkIn, &checkOut, &requested))
	require.Equal(t, window(0), checkIn)
	require.Equal(t, window(2), checkOut)
	require.Equal(t, int32(120), requested)

	edited := saved
	edited.Positions = append([]school.TaskPosition(nil), saved.Positions...)
	edited.Positions[0].EndsAt = window(3)
	_, err = s.SaveTask(ctx, teacher, edited, nil, nil)
	require.NoError(t, err)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT check_in,check_out,requested_minutes FROM school_enrollment WHERE id=?", enrollmentID).Scan(&checkIn, &checkOut, &requested))
	require.Equal(t, window(0), checkIn)
	require.Equal(t, window(3), checkOut)
	require.Equal(t, int32(180), requested)

	closed := edited
	closed.PositionsEnabled = false
	closed.Positions = nil
	_, err = s.SaveTask(ctx, teacher, closed, nil, nil)
	require.ErrorContains(t, err, "不能关闭岗位分配")

	deleted := edited
	deleted.Positions = []school.TaskPosition{edited.Positions[1]}
	_, err = s.SaveTask(ctx, teacher, deleted, nil, nil)
	require.NoError(t, err)
	var count int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_enrollment WHERE id=?", enrollmentID).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_task_position WHERE id=? AND deleted_at IS NULL", saved.Positions[0].ID).Scan(&count))
	require.Zero(t, count)

	closed = findTask(t, s, teacher, taskID)
	closed.PositionsEnabled = false
	closed.Positions = nil
	_, err = s.SaveTask(ctx, teacher, closed, nil, nil)
	require.NoError(t, err)
}

func TestTaskPositionsRepeatAcrossDays(t *testing.T) {
	s, _, _, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2030, 5, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	at := func(day, hour int) string {
		return time.Date(2030, 5, day, hour, 0, 0, 0, start.Location()).UTC().Format(time.RFC3339)
	}
	task := school.Task{
		Title:              "长期岗位",
		Description:        "说明",
		Location:           "书院",
		StartsAt:           at(1, 9),
		Deadline:           at(1, 8),
		AllowRepeat:        true,
		ParticipationStart: "2030-05-01",
		ParticipationEnd:   "2030-05-03",
		PositionsEnabled:   true,
		Positions: []school.TaskPosition{
			{Name: "第一天", StartsAt: at(1, 9), EndsAt: at(1, 11), Capacity: 2},
			{Name: "第二天", StartsAt: at(2, 9), EndsAt: at(2, 11), Capacity: 2},
			{Name: "第三天", StartsAt: at(3, 9), EndsAt: at(3, 11), Capacity: 2},
			{Name: "第一天下午", StartsAt: at(1, 10), EndsAt: at(1, 12), Capacity: 2},
		},
	}
	_, err := s.SaveTask(ctx, teacher, task, nil, nil)
	require.NoError(t, err)
	var taskID int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
	saved := findTask(t, s, teacher, taskID)
	require.True(t, saved.AllowRepeat)
	require.Len(t, saved.Positions, 4)
	require.Equal(t, int32(8), saved.Capacity)

	first := positionByName(t, saved, "第一天")
	second := positionByName(t, saved, "第二天")
	third := positionByName(t, saved, "第三天")
	overlap := positionByName(t, saved, "第一天下午")
	require.NoError(t, s.ClaimPosition(ctx, student, taskID, first.ID, []byte("signature")))
	require.ErrorIs(t, s.ClaimPosition(ctx, student, taskID, first.ID, []byte("signature")), school.ErrConflict)
	require.ErrorContains(t, s.ClaimPosition(ctx, student, taskID, overlap.ID, []byte("signature")), "时间重叠")
	require.NoError(t, s.ClaimPosition(ctx, student, taskID, second.ID, []byte("signature")))

	viewed := findTask(t, s, student, taskID)
	require.Equal(t, int32(2), viewed.Claimed)
	require.True(t, positionByName(t, viewed, "第一天").ClaimedByMe)
	require.False(t, positionByName(t, viewed, "第三天").ClaimedByMe)
	require.True(t, viewed.CanClaim)

	var firstEnrollment int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment WHERE position_id=? AND student_id=?", first.ID, student.ID).Scan(&firstEnrollment))
	var repeat int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT repeat_entry FROM school_enrollment WHERE id=?", firstEnrollment).Scan(&repeat))
	require.Equal(t, 1, repeat)

	_, err = s.Submit(ctx, student, firstEnrollment, "说明", nil)
	require.NoError(t, err)
	require.NoError(t, s.Review(ctx, teacher, firstEnrollment, true, 120, ""))

	edited := viewed
	edited.Positions = append([]school.TaskPosition(nil), viewed.Positions...)
	for index := range edited.Positions {
		if edited.Positions[index].ID == first.ID {
			edited.Positions[index].EndsAt = at(1, 10)
		}
	}
	_, err = s.SaveTask(ctx, teacher, edited, nil, nil)
	require.NoError(t, err)
	var checkIn, checkOut string
	var requested, credited int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT check_in,check_out,requested_minutes FROM school_enrollment WHERE id=?", firstEnrollment).Scan(&checkIn, &checkOut, &requested))
	require.Equal(t, at(1, 9), checkIn)
	require.Equal(t, at(1, 10), checkOut)
	require.Equal(t, 60, requested)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", firstEnrollment).Scan(&credited))
	require.Equal(t, 60, credited)

	current := findTask(t, s, teacher, taskID)
	kept := []school.TaskPosition{}
	for _, position := range current.Positions {
		if position.ID != first.ID {
			kept = append(kept, position)
		}
	}
	current.Positions = kept
	_, err = s.SaveTask(ctx, teacher, current, nil, nil)
	require.NoError(t, err)
	var deletedAt string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COALESCE(deleted_at,'') FROM school_task_position WHERE id=?", first.ID).Scan(&deletedAt))
	require.NotEmpty(t, deletedAt)
	var credits int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit WHERE enrollment_id=?", firstEnrollment).Scan(&credits))
	require.Equal(t, 1, credits)

	current = findTask(t, s, teacher, taskID)
	kept = []school.TaskPosition{}
	for _, position := range current.Positions {
		if position.ID != second.ID {
			kept = append(kept, position)
		}
	}
	current.Positions = kept
	_, err = s.SaveTask(ctx, teacher, current, nil, nil)
	require.NoError(t, err)
	var secondEnrollment int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_enrollment WHERE position_id=?", second.ID).Scan(&secondEnrollment))
	require.Zero(t, secondEnrollment)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_task_position WHERE id=?", second.ID).Scan(&secondEnrollment))
	require.Zero(t, secondEnrollment)

	_ = third
}

func TestTaskPositionsCannotEnableAfterClaims(t *testing.T) {
	s, _, _, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	start := time.Date(2030, 5, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	task := school.Task{
		Title:            "普通活动",
		Description:      "说明",
		Location:         "书院",
		StartsAt:         start.Format(time.RFC3339),
		Deadline:         start.Add(-time.Hour).Format(time.RFC3339),
		Capacity:         5,
		EstimatedMinutes: 120,
	}
	_, err := s.SaveTask(ctx, teacher, task, nil, nil)
	require.NoError(t, err)
	var taskID int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
	require.NoError(t, s.Claim(ctx, student, taskID, []byte("signature")))

	edited := task
	edited.ID = taskID
	edited.PositionsEnabled = true
	edited.Positions = []school.TaskPosition{{Name: "上午", StartsAt: start.Format(time.RFC3339), EndsAt: start.Add(2 * time.Hour).Format(time.RFC3339), Capacity: 5}}
	_, err = s.SaveTask(ctx, teacher, edited, nil, nil)
	require.ErrorContains(t, err, "不能开启岗位分配")
}
