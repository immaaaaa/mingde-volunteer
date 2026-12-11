package volunteer

import (
	"math"
	"strings"
	"time"
)

const minutesPerTenthHour = 6

// HoursArchiveDeadline returns the end of the seven-day recovery window.
func HoursArchiveDeadline(archivedAt string) (time.Time, error) {
	archived, err := time.Parse(time.RFC3339, archivedAt)
	if err != nil {
		return time.Time{}, err
	}
	return archived.Add(7 * 24 * time.Hour), nil
}

// HourTenths converts stored minutes to the 0.1-hour reporting unit.
func HourTenths(minutes int32) int32 {
	return (minutes + minutesPerTenthHour/2) / minutesPerTenthHour
}

func validHourMinutes(minutes int32) bool {
	return minutes >= 1 && minutes <= 1440
}

const invalidHours = InvalidInput("请输入 1 分钟至 24 小时的有效工时")

// ApprovedMinutes uses the default award unless the reviewer specifies a valid override with a reason.
func ApprovedMinutes(estimate, minutes int32, reason string) (int32, error) {
	defaultMinutes := estimate
	if minutes == 0 {
		minutes = defaultMinutes
	}
	if !validHourMinutes(minutes) {
		return 0, invalidHours
	}
	if minutes != defaultMinutes && reason == "" {
		return 0, InvalidInput("调整工时需要填写原因")
	}
	return minutes, nil
}

// NormalizeTask validates an activity and canonicalizes its date values.
func NormalizeTask(task *Task) error {
	if task.AllowRepeat {
		first, firstErr := time.Parse(time.DateOnly, task.ParticipationStart)
		last, lastErr := time.Parse(time.DateOnly, task.ParticipationEnd)
		if firstErr != nil || lastErr != nil || last.Before(first) || first.Year() < 1900 || last.Year() >= 9999 {
			return InvalidInput("请填写有效的可参与起止日期")
		}
		if !task.PositionsEnabled {
			// Keep the stored start as the range opening; each visit supplies its own actual times.
			zone := time.FixedZone("Asia/Shanghai", 8*60*60)
			task.StartsAt = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, zone).UTC().Format(time.RFC3339)
		}
	}
	if err := normalizePositions(task); err != nil {
		return err
	}
	start, err := time.Parse(time.RFC3339, task.StartsAt)
	if err != nil {
		return InvalidInput("请输入有效的活动时间")
	}
	task.StartsAt = start.UTC().Format(time.RFC3339)
	deadline, err := time.Parse(time.RFC3339, task.Deadline)
	if err != nil {
		return InvalidInput("请输入有效的报名截止时间")
	}
	task.Deadline = deadline.UTC().Format(time.RFC3339)
	if !validHourMinutes(task.EstimatedMinutes) {
		return invalidHours
	}
	if task.Capacity < 1 || task.Capacity > 10000 ||
		strings.TrimSpace(task.Title) == "" || len(task.Title) > 250 ||
		strings.TrimSpace(task.Description) == "" || len(task.Description) > 10000 ||
		strings.TrimSpace(task.Location) == "" || len(task.Location) > 300 {
		return ErrInvalid
	}
	if p := task.Coordinates; p != nil && (math.IsNaN(p.Latitude) || math.IsNaN(p.Longitude) ||
		math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180) {
		return InvalidInput("请输入有效的地点坐标")
	}
	return nil
}

// normalizePositions validates position slots and derives the activity dates and quota from them.
func normalizePositions(task *Task) error {
	if !task.PositionsEnabled {
		task.Positions = nil
		return nil
	}
	if len(task.Positions) == 0 || len(task.Positions) > 20 {
		return InvalidInput("请设置 1 至 20 个岗位")
	}
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	names := make(map[string]bool, len(task.Positions))
	var earliest, latest time.Time
	var capacity, minutes int32
	for index := range task.Positions {
		position := &task.Positions[index]
		position.Name = strings.TrimSpace(position.Name)
		if position.Name == "" || len(position.Name) > 50 {
			return InvalidInput("请填写 1 至 50 个字符的岗位名称")
		}
		if names[position.Name] {
			return InvalidInput("岗位名称不能重复")
		}
		names[position.Name] = true
		start, startErr := time.Parse(time.RFC3339, position.StartsAt)
		end, endErr := time.Parse(time.RFC3339, position.EndsAt)
		if startErr != nil || endErr != nil {
			return InvalidInput("请填写有效的岗位开始和结束时间")
		}
		if !end.After(start) || end.Sub(start) > 24*time.Hour {
			return InvalidInput("岗位结束时间须晚于开始时间且不超过 24 小时")
		}
		position.StartsAt = start.UTC().Format(time.RFC3339)
		position.EndsAt = end.UTC().Format(time.RFC3339)
		if task.AllowRepeat && (start.In(zone).Format(time.DateOnly) < task.ParticipationStart || end.In(zone).Format(time.DateOnly) > task.ParticipationEnd) {
			return InvalidInput("岗位时间须在可参与日期范围内")
		}
		position.Minutes = int32(end.Sub(start) / time.Minute)
		if position.Capacity < 1 || position.Capacity > 10000 {
			return InvalidInput("请填写 1 至 10000 的岗位名额")
		}
		if earliest.IsZero() || start.Before(earliest) {
			earliest = start
		}
		if end.After(latest) {
			latest = end
		}
		capacity += position.Capacity
		if position.Minutes > minutes {
			minutes = position.Minutes
		}
	}
	if capacity > 10000 {
		return InvalidInput("岗位名额合计不能超过 10000")
	}
	if !task.AllowRepeat {
		if latest.Sub(earliest) > 24*time.Hour {
			return InvalidInput("各岗位须在同一天内完成")
		}
		day := earliest.In(zone).Format(time.DateOnly)
		for index := range task.Positions {
			start, _ := time.Parse(time.RFC3339, task.Positions[index].StartsAt)
			if start.In(zone).Format(time.DateOnly) != day {
				return InvalidInput("各岗位须在同一天内开始")
			}
		}
	}
	task.StartsAt = earliest.UTC().Format(time.RFC3339)
	task.Capacity = capacity
	task.EstimatedMinutes = minutes
	return nil
}

// NormalizeVolunteerNumber validates a volunteer number and preserves its leading zeros.
func NormalizeVolunteerNumber(value string) (string, error) {
	number := strings.TrimSpace(value)
	if len(number) > 40 || strings.Trim(number, "@-_") == "" || strings.Trim(number, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ@-_") != "" {
		return "", InvalidInput("请填写有效义工号，最多 40 个字符")
	}
	return number, nil
}

// NormalizePhone validates and normalizes a student's phone number.
func NormalizePhone(value string) (string, error) {
	phone := strings.TrimSpace(value)
	if len(phone) != 11 || phone[0] != '1' || strings.Trim(phone, "0123456789") != "" {
		return "", InvalidInput("请填写 11 位手机号")
	}
	return phone, nil
}
