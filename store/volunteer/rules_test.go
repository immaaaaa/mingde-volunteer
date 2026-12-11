package volunteer

import (
	"strings"
	"testing"
	"time"
)

func validTask(startsAt, deadline time.Time) Task {
	return Task{
		Title:            "图书整理",
		Description:      "协助整理图书",
		Location:         "图书馆",
		Capacity:         1,
		EstimatedMinutes: 60,
		StartsAt:         startsAt.Format(time.RFC3339),
		Deadline:         deadline.Format(time.RFC3339),
	}
}

// Past start and deadline times are accepted so activities can be backfilled.
func TestNormalizeTaskAllowsPastTimes(t *testing.T) {
	now := time.Now().UTC()
	start := now.Add(-48 * time.Hour)
	deadline := now.Add(-72 * time.Hour)
	task := validTask(start, deadline)
	if err := NormalizeTask(&task); err != nil {
		t.Fatalf("NormalizeTask rejected past times: %v", err)
	}
	if task.StartsAt != start.UTC().Format(time.RFC3339) || task.Deadline != deadline.UTC().Format(time.RFC3339) {
		t.Fatalf("times were not canonicalized: %q %q", task.StartsAt, task.Deadline)
	}
}

// A deadline after the activity start is allowed; organizers may keep signups open late.
func TestNormalizeTaskAllowsDeadlineAfterStart(t *testing.T) {
	now := time.Now().UTC()
	deadline := now.Add(3 * time.Hour)
	task := validTask(now.Add(2*time.Hour), deadline)
	if err := NormalizeTask(&task); err != nil {
		t.Fatalf("NormalizeTask rejected a late deadline: %v", err)
	}
	if task.Deadline != deadline.UTC().Format(time.RFC3339) {
		t.Fatalf("deadline was not canonicalized: %q", task.Deadline)
	}
}

// Repeat activities accept a signup deadline outside the participation dates.
func TestNormalizeTaskAllowsDeadlineOutsideRepeatRange(t *testing.T) {
	start := time.Date(2030, 5, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	task := validTask(start, start.AddDate(0, 0, 10))
	task.AllowRepeat = true
	task.ParticipationStart = "2030-05-01"
	task.ParticipationEnd = "2030-05-03"
	if err := NormalizeTask(&task); err != nil {
		t.Fatalf("NormalizeTask rejected a deadline outside the repeat range: %v", err)
	}
}

func TestNormalizeRepeatTaskUsesParticipationRange(t *testing.T) {
	for _, start := range []string{"", "invalid", "2020-01-01T00:00:00Z"} {
		t.Run(start, func(t *testing.T) {
			task := validTask(time.Now(), time.Now())
			task.StartsAt = start
			task.AllowRepeat = true
			task.ParticipationStart = "2030-05-01"
			task.ParticipationEnd = "2030-05-31"
			if err := NormalizeTask(&task); err != nil {
				t.Fatalf("repeat activity required a fixed start: %v", err)
			}
			if task.StartsAt != "2030-04-30T16:00:00Z" {
				t.Fatalf("expected the range opening in Beijing time, got %q", task.StartsAt)
			}
		})
	}
}

func TestNormalizeTaskStillRequiresOrdinaryStart(t *testing.T) {
	task := validTask(time.Now(), time.Now())
	task.StartsAt = ""
	if err := NormalizeTask(&task); err == nil {
		t.Fatal("ordinary activity accepted a missing start")
	}
}

func positionTask() Task {
	start := time.Date(2030, 5, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	task := validTask(start, start.Add(-time.Hour))
	task.PositionsEnabled = true
	task.Positions = []TaskPosition{
		{Name: "上午", StartsAt: start.Format(time.RFC3339), EndsAt: start.Add(2 * time.Hour).Format(time.RFC3339), Capacity: 5},
		{
			Name:     "下午",
			StartsAt: start.Add(4 * time.Hour).Format(time.RFC3339),
			EndsAt:   start.Add(6*time.Hour + 30*time.Minute).Format(time.RFC3339),
			Capacity: 3,
		},
	}
	return task
}

// Positions drive the activity window, quota and default hours.
func TestNormalizeTaskBuildsPositions(t *testing.T) {
	task := positionTask()
	if err := NormalizeTask(&task); err != nil {
		t.Fatalf("NormalizeTask rejected positions: %v", err)
	}
	if task.Capacity != 8 || task.EstimatedMinutes != 150 {
		t.Fatalf("positions did not derive quota and hours: %d %d", task.Capacity, task.EstimatedMinutes)
	}
	if task.StartsAt != "2030-05-01T01:00:00Z" {
		t.Fatalf("activity start was not the earliest position: %s", task.StartsAt)
	}
	if task.Positions[0].Minutes != 120 || task.Positions[1].Minutes != 150 {
		t.Fatalf("position minutes were not derived: %d %d", task.Positions[0].Minutes, task.Positions[1].Minutes)
	}
}

func TestNormalizeTaskRejectsBadPositions(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Task)
		message string
	}{
		{"duplicate names", func(task *Task) { task.Positions[1].Name = "上午" }, "岗位名称不能重复"},
		{"different start day", func(task *Task) {
			start := time.Date(2030, 5, 2, 8, 0, 0, 0, time.FixedZone("CST", 8*3600))
			task.Positions[1].StartsAt = start.Format(time.RFC3339)
			task.Positions[1].EndsAt = start.Add(time.Hour).Format(time.RFC3339)
		}, "各岗位须在同一天内开始"},
		{"ends before start", func(task *Task) { task.Positions[0].EndsAt = task.Positions[0].StartsAt }, "岗位结束时间须晚于开始时间"},
		{"zero capacity", func(task *Task) { task.Positions[0].Capacity = 0 }, "岗位名额"},
		{"repeat outside range", func(task *Task) {
			task.AllowRepeat = true
			task.ParticipationStart = "2030-05-02"
			task.ParticipationEnd = "2030-05-03"
		}, "岗位时间须在可参与日期范围内"},
		{"empty positions", func(task *Task) { task.Positions = nil }, "1 至 20 个岗位"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			task := positionTask()
			testCase.mutate(&task)
			err := NormalizeTask(&task)
			if err == nil || !strings.Contains(err.Error(), testCase.message) {
				t.Fatalf("expected %q error, got %v", testCase.message, err)
			}
		})
	}
}

// Repeat activities may place slots on different days inside the participation range.
func TestNormalizeTaskAllowsRepeatPositionsAcrossDays(t *testing.T) {
	task := positionTask()
	task.AllowRepeat = true
	task.ParticipationStart = "2030-05-01"
	task.ParticipationEnd = "2030-05-02"
	task.Positions[1].StartsAt = "2030-05-02T01:00:00Z"
	task.Positions[1].EndsAt = "2030-05-02T03:30:00Z"
	if err := NormalizeTask(&task); err != nil {
		t.Fatalf("NormalizeTask rejected repeat positions: %v", err)
	}
	if task.Positions[1].Minutes != 150 {
		t.Fatalf("position minutes were not derived: %d", task.Positions[1].Minutes)
	}
}

// Disabling positions drops the stored slots.
func TestNormalizeTaskClearsDisabledPositions(t *testing.T) {
	task := positionTask()
	task.PositionsEnabled = false
	if err := NormalizeTask(&task); err != nil {
		t.Fatalf("NormalizeTask rejected disabled positions: %v", err)
	}
	if task.Positions != nil {
		t.Fatalf("expected positions to be cleared, got %+v", task.Positions)
	}
}
