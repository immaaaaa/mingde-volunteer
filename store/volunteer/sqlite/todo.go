package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	school "github.com/usememos/memos/store/volunteer"
)

// TodoItems derives reminders from live records; completed work disappears automatically.
func (s *Store) TodoItems(ctx context.Context, who school.Actor) ([]school.Todo, error) {
	items := []school.Todo{}
	if who.Role != "admin" && who.Role != "teacher" && who.Role != "student" {
		return nil, school.ErrForbidden
	}
	if who.Role == "student" {
		phone, err := s.StudentPhone(ctx, who)
		if err != nil {
			return nil, err
		}
		number, err := s.VolunteerNumber(ctx, who)
		if err != nil {
			return nil, err
		}
		if phone == "" || number == "" {
			items = append(items, school.Todo{Key: "profile", Version: phone + ":" + number, Kind: "profile", Title: "补齐个人资料", Detail: "请补齐手机号和义工号，便于生成签到材料。", Count: 1})
		}
		notices, err := s.db.QueryContext(ctx, `SELECT id,title,detail,COALESCE(task_id,0),created_at FROM school_notice
			WHERE user_id=? AND read_at IS NULL ORDER BY id DESC`, who.ID)
		if err != nil {
			return nil, err
		}
		for notices.Next() {
			var id, taskID int32
			var title, detail, createdAt string
			if err := notices.Scan(&id, &title, &detail, &taskID, &createdAt); err != nil {
				notices.Close()
				return nil, err
			}
			items = append(items, school.Todo{Key: "notice:" + strconv.Itoa(int(id)), Version: createdAt, Kind: "notice", Title: title, Detail: detail, Count: 1, Entries: []school.TodoEntry{{TaskID: taskID, Label: title}}})
		}
		if err := notices.Close(); err != nil {
			return nil, err
		}
		if err := notices.Err(); err != nil {
			return nil, err
		}
		own, err := s.todoEnrollments(ctx, who, true)
		if err != nil {
			return nil, err
		}
		for _, e := range own {
			kind, detail := "", ""
			if e.Status == "returned" {
				kind, detail = "returned", e.Reason
			}
			if e.NeedsSignature {
				kind, detail = "signature", "获批记录还没有签名，请补签签到表。"
			}
			if kind != "" {
				items = append(items, school.Todo{Key: kind + ":" + strconv.Itoa(int(e.ID)), Version: strconv.Itoa(int(e.ReviewRevision)), Kind: kind, Title: e.Title, Detail: detail, Count: 1, Entries: []school.TodoEntry{{EnrollmentID: e.ID, Label: e.StudentName, CheckIn: e.CheckIn}}})
			}
		}
	}
	reviews, err := s.todoEnrollments(ctx, who, false)
	if err != nil {
		return nil, err
	}
	groups := map[int32][]school.Enrollment{}
	for _, e := range reviews {
		if e.Status == "submitted" {
			groups[e.TaskID] = append(groups[e.TaskID], e)
		}
	}
	ids := make([]int, 0, len(groups))
	for id := range groups {
		ids = append(ids, int(id))
	}
	slices.Sort(ids)
	for _, id := range ids {
		entries := groups[int32(id)]
		var revision strings.Builder
		item := school.Todo{Key: "approval:" + strconv.Itoa(id), Kind: "approval", Title: entries[0].Title, Count: len(entries), Detail: fmt.Sprintf("%d 条工时申请待审批", len(entries))}
		for _, e := range entries {
			fmt.Fprintf(&revision, "%d:%d;", e.ID, e.ReviewRevision)
			item.Entries = append(item.Entries, school.TodoEntry{EnrollmentID: e.ID, Label: e.StudentName, CheckIn: e.CheckIn})
		}
		sum := sha256.Sum256([]byte(revision.String()))
		item.Version = hex.EncodeToString(sum[:])
		items = append(items, item)
	}
	if who.Role == "admin" || who.Role == "teacher" {
		requests, err := s.db.QueryContext(ctx, `SELECT x.id,t.id,t.title,x.name,x.check_in FROM school_invitation_submission x
			JOIN school_task t ON t.id=x.task_id WHERE x.state='pending' AND (?='admin' OR t.teacher_id=?) ORDER BY t.id,x.id`, who.Role, who.ID)
		if err != nil {
			return nil, err
		}
		defer requests.Close()
		var current *school.Todo
		for requests.Next() {
			var id, taskID int32
			var title, name, checkIn string
			if err := requests.Scan(&id, &taskID, &title, &name, &checkIn); err != nil {
				return nil, err
			}
			key := "invitation:" + strconv.Itoa(int(taskID))
			if current == nil || current.Key != key {
				items = append(items, school.Todo{Key: key, Kind: "activity", Title: title, Detail: "邀请填写的参与记录待确认"})
				current = &items[len(items)-1]
			}
			current.Count++
			current.Version += strconv.Itoa(int(id)) + ";"
			current.Entries = append(current.Entries, school.TodoEntry{TaskID: taskID, Label: name, CheckIn: checkIn})
		}
		if err := requests.Err(); err != nil {
			return nil, err
		}
		if err := requests.Close(); err != nil {
			return nil, err
		}
		registrations, err := s.Registrations(ctx, who)
		if err != nil {
			return nil, err
		}
		if len(registrations) > 0 {
			var revision strings.Builder
			entries := []school.TodoEntry{}
			for _, r := range registrations {
				fmt.Fprintf(&revision, "%d;", r.ID)
				entries = append(entries, school.TodoEntry{RegistrationID: r.ID, Label: r.Name + " · " + r.Username})
			}
			sum := sha256.Sum256([]byte(revision.String()))
			items = append(items, school.Todo{Key: "registrations", Version: hex.EncodeToString(sum[:]), Kind: "registrations", Title: "学生注册待审核", Detail: fmt.Sprintf("%d 份注册申请待审核", len(registrations)), Count: len(registrations), Entries: entries})
		}
	}
	return items, nil
}

// TodoReadVersions returns per-account read receipts, separate from task completion.
func (s *Store) TodoReadVersions(ctx context.Context, who school.Actor) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT todo_key,version FROM school_todo_read WHERE user_id=?", who.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var key, version string
		if err := rows.Scan(&key, &version); err != nil {
			return nil, err
		}
		result[key] = version
	}
	return result, rows.Err()
}

// MarkTodosRead stores receipts already checked against the visible live items by the transport.
func (s *Store) MarkTodosRead(ctx context.Context, who school.Actor, items []school.TodoReceipt) error {
	if len(items) > 500 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		for _, item := range items {
			if len(item.Key) > 128 || len(item.Version) > 128 || item.Key == "" {
				return school.ErrInvalid
			}
			if rest, ok := strings.CutPrefix(item.Key, "notice:"); ok {
				id, err := strconv.Atoi(rest)
				if err != nil || id < 1 {
					return school.ErrInvalid
				}
				if _, err := tx.ExecContext(ctx, "UPDATE school_notice SET read_at=? WHERE id=? AND user_id=? AND read_at IS NULL", now(), id, who.ID); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_todo_read VALUES(?,?,?) ON CONFLICT(user_id,todo_key) DO UPDATE SET version=excluded.version", who.ID, item.Key, item.Version); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) todoEnrollments(ctx context.Context, who school.Actor, own bool) ([]school.Enrollment, error) {
	where := "e.status='submitted'"
	args := []any{}
	if own {
		where = "e.student_id=? AND ((e.status='returned' AND t.deleted_at IS NULL) OR (e.status='approved' AND e.signature_required=1 AND e.signature IS NULL))"
		args = append(args, who.ID)
	} else if who.Role == "teacher" {
		where += " AND t.teacher_id=?"
		args = append(args, who.ID)
	} else if who.Role == "student" {
		where += " AND t.reviewer_student_id=? AND e.student_id<>? AND e.entered_by IS NULL"
		args = append(args, who.ID, who.ID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,e.task_id,t.title,COALESCE(NULLIF(u.nickname,''),u.username),e.status,e.review_reason,e.review_revision,COALESCE(e.check_in,''),e.status='approved' AND e.signature_required=1 AND e.signature IS NULL FROM school_enrollment e JOIN school_task t ON t.id=e.task_id JOIN user u ON u.id=e.student_id WHERE `+where+" ORDER BY e.id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []school.Enrollment{}
	for rows.Next() {
		var e school.Enrollment
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Title, &e.StudentName, &e.Status, &e.Reason, &e.ReviewRevision, &e.CheckIn, &e.NeedsSignature); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
