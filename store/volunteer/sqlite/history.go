package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

// ImportHistory validates the same source rows for preview and atomic import.
func (s *Store) ImportHistory(ctx context.Context, who school.Actor, rows []school.HistoryRow, apply bool) (school.HistoryPreview, error) {
	var preview school.HistoryPreview
	if who.Role != "admin" {
		return preview, school.ErrForbidden
	}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		people := map[string]string{}
		groups := map[string][]school.HistoryRow{}
		seen := map[[4]string]bool{}
		intervals := map[string][]school.HistoryRow{}
		for _, r := range rows {
			key := [4]string{r.Number, r.Project, r.Start.UTC().Format(time.RFC3339), r.End.UTC().Format(time.RFC3339)}
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_import_record WHERE number=? AND project=? AND starts_at=? AND ends_at=?)", key[0], key[1], key[2], key[3]).Scan(&exists); err != nil {
				return err
			}
			if exists || seen[key] {
				preview.Skipped++
				continue
			}
			seen[key] = true
			for _, prev := range intervals[r.Number] {
				if r.Start.Before(prev.End) && prev.Start.Before(r.End) {
					return school.InvalidInput("服务时段重叠，请核对：" + r.Name)
				}
			}
			intervals[r.Number] = append(intervals[r.Number], r)
			if n, ok := people[r.Number]; ok && n != r.Name {
				return school.InvalidInput("同一义工号对应多个姓名")
			}
			people[r.Number] = r.Name
			group := r.Start.Format("2006-01 ") + r.Title
			groups[group] = append(groups[group], r)
			preview.Minutes += r.Minutes
			preview.Rows++
		}
		preview.People = len(people)
		students := map[string]int32{}
		for number, name := range people {
			var id int32
			var nickname string
			err := tx.QueryRowContext(ctx, "SELECT u.id,u.nickname FROM user u JOIN school_profile p ON p.user_id=u.id WHERE p.volunteer_number=? AND p.role='student'", number).Scan(&id, &nickname)
			if errors.Is(err, sql.ErrNoRows) {
				if !apply {
					continue
				}
				u, err := s.users.CreateUserTx(ctx, tx, &store.User{Username: "external-" + strings.ToLower(rand.Text()), Nickname: name, Role: store.RoleUser, RowStatus: store.Archived})
				if err != nil {
					return err
				}
				id = u.ID
				if _, err = tx.ExecContext(ctx, "UPDATE user SET row_status='ARCHIVED' WHERE id=?", id); err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, "INSERT INTO school_profile(user_id,role,volunteer_number) VALUES(?,'student',?)", id, number); err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, "INSERT INTO school_historical_student(user_id) VALUES(?)", id); err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else if nickname != name {
				return school.InvalidInput("义工号与已有档案姓名不符，请核对：" + name)
			}
			students[number] = id
		}
		for group, entries := range groups {
			slices.SortStableFunc(entries, func(a, b school.HistoryRow) int { return a.Start.Compare(b.Start) })
			first := entries[0]
			var teacher, count int
			var role string
			err := tx.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(MIN(u.id),0),CASE WHEN u.role='ADMIN' THEN 'admin' ELSE 'teacher' END FROM user u LEFT JOIN school_profile p ON p.user_id=u.id WHERE u.row_status='NORMAL' AND (u.role='ADMIN' OR p.role='teacher') AND u.nickname=?`, first.Witness).Scan(&count, &teacher, &role)
			if err != nil {
				return err
			}
			if count != 1 {
				return school.InvalidInput("证明人未唯一匹配教师或管理员：" + first.Witness)
			}
			slots := map[string]int{}
			firstSlot := map[string]string{}
			var duties []string
			seenDuty := map[string]bool{}
			last := first.End
			repeat := false
			for _, r := range entries {
				if r.Witness != first.Witness {
					return school.InvalidInput(group + " 证明人不一致")
				}
				if r.End.After(last) {
					last = r.End
				}
				if !r.Start.Equal(first.Start) || !r.End.Equal(first.End) {
					repeat = true
				}
				if r.Position != "" {
					if _, exists := firstSlot[r.Position]; !exists {
						firstSlot[r.Position] = slotName(r)
						for _, part := range strings.FieldsFunc(r.Position, func(c rune) bool { return strings.ContainsRune("、及，,；;", c) }) {
							duty := strings.TrimSpace(part)
							if duty != "" && !seenDuty[duty] {
								seenDuty[duty] = true
								duties = append(duties, duty)
							}
						}
					}
					slots[slotName(r)]++
				}
			}
			preview.Activities = append(preview.Activities, group+" · "+first.Witness)
			if !apply {
				continue
			}
			start := first.Start.UTC().Format(time.RFC3339)
			description := "历史工时导入"
			if len(duties) > 0 {
				description = strings.Join(duties, "、")
			}
			var task int
			err = tx.QueryRowContext(ctx, `INSERT INTO school_task(teacher_id,publisher_role,title,description,location,starts_at,deadline,capacity,estimated_minutes,allow_repeat,participation_start,participation_end,positions_enabled)
 VALUES(?,?,?,?,'原表未提供地点',?,?,?,?,?,?,?,?) RETURNING id`, teacher, role, first.Title, description, start, start, len(entries), first.Minutes, repeat, first.Start.Format(time.DateOnly), last.Format(time.DateOnly), len(slots) > 0).Scan(&task)
			if err != nil {
				return err
			}
			positions := map[string]int{}
			for _, r := range entries {
				in, out := r.Start.UTC().Format(time.RFC3339), r.End.UTC().Format(time.RFC3339)
				var pos any
				if r.Position != "" {
					name := slotName(r)
					id, ok := positions[name]
					if !ok {
						label := r.Position
						if firstSlot[r.Position] != name {
							label = name
						}
						err = tx.QueryRowContext(ctx, `INSERT INTO school_task_position(task_id,name,starts_at,ends_at,minutes,capacity,sort_order) VALUES(?,?,?,?,?,?,?) RETURNING id`, task, label, in, out, r.Minutes, slots[name], len(positions)).Scan(&id)
						if err != nil {
							return err
						}
						positions[name] = id
					}
					pos = id
				}
				var enrollment int
				err = tx.QueryRowContext(ctx, `INSERT INTO school_enrollment(task_id,student_id,position_id,status,reviewed_by,reviewed_at,check_in,check_out,entered_by,repeat_entry) VALUES(?,?,?,'approved',?,?,?,?,?,?) RETURNING id`, task, students[r.Number], pos, teacher, now(), in, out, who.ID, repeat).Scan(&enrollment)
				if err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, "INSERT INTO school_credit(enrollment_id,minutes) VALUES(?,?)", enrollment, r.Minutes); err != nil {
					return err
				}
				if _, err = tx.ExecContext(ctx, "INSERT INTO school_import_record(number,project,starts_at,ends_at,witness,minutes,enrollment_id) VALUES(?,?,?,?,?,?,?)", r.Number, r.Project, in, out, r.Witness, r.Minutes, enrollment); err != nil {
					return err
				}
			}
		}
		slices.Sort(preview.Activities)
		return nil
	})
	return preview, err
}

func slotName(r school.HistoryRow) string {
	return r.Position + "（" + r.Start.Format("01-02 15:04") + "–" + r.End.Format("15:04") + "）"
}
