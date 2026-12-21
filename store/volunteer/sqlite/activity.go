package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

type activityReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// PendingActivityInvitations groups external applications within the reviewer's activity scope.
func (s *Store) PendingActivityInvitations(ctx context.Context, who school.Actor) ([]school.ActivityDetail, error) {
	if who.Role != "admin" && who.Role != "teacher" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT t.id FROM school_task t JOIN school_invitation_submission x ON x.task_id=t.id
		WHERE x.state='pending' AND (?='admin' OR t.teacher_id=?) ORDER BY t.id DESC`, who.Role, who.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int32
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	result := []school.ActivityDetail{}
	for _, id := range ids {
		detail, err := s.ActivityDetail(ctx, who, id)
		if err != nil {
			return nil, err
		}
		pending := []school.ActivityParticipant{}
		for _, record := range detail.Records {
			if record.Kind == "invitation" && record.Status == "pending" {
				pending = append(pending, record)
			}
		}
		detail.Records = pending
		result = append(result, detail)
	}
	return result, nil
}

func readActivity(ctx context.Context, db activityReader, taskID int32) (school.ActivityInfo, int32, int32, bool, bool, error) {
	var activity school.ActivityInfo
	var owner, delegate int32
	var hidden, deleted bool
	err := db.QueryRowContext(ctx, `SELECT t.id,t.title,t.description,t.location,t.starts_at,t.deadline,t.estimated_minutes,t.allow_repeat,
		t.participation_start,t.participation_end,COALESCE(NULLIF(u.nickname,''),u.username),t.teacher_id,COALESCE(t.reviewer_student_id,0),t.hidden,t.deleted_at IS NOT NULL,t.positions_enabled
		FROM school_task t JOIN user u ON u.id=t.teacher_id WHERE t.id=?`, taskID).Scan(
		&activity.ID, &activity.Title, &activity.Description, &activity.Location, &activity.StartsAt, &activity.Deadline, &activity.EstimatedMinutes,
		&activity.AllowRepeat, &activity.ParticipationStart, &activity.ParticipationEnd, &activity.TeacherName, &owner, &delegate, &hidden, &deleted, &activity.PositionsEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		err = school.ErrForbidden
	}
	return activity, owner, delegate, hidden, deleted, err
}

func activityManager(who school.Actor, owner int32) bool {
	return who.Role == "admin" || (who.Role == "teacher" && who.ID == owner)
}

func participantIdentity(ctx context.Context, db activityReader, number, volunteer string) (*school.ParticipantIdentity, bool, error) {
	var person school.ParticipantIdentity
	err := db.QueryRowContext(ctx, `SELECT u.id,COALESCE(NULLIF(u.nickname,''),u.username),
		CASE WHEN h.user_id IS NOT NULL THEN COALESCE(h.student_number,'') ELSE u.username END,COALESCE(p.volunteer_number,'')
		FROM school_profile p JOIN user u ON u.id=p.user_id LEFT JOIN school_historical_student h ON h.user_id=u.id
		WHERE p.role='student' AND (u.row_status='NORMAL' OR h.user_id IS NOT NULL)
		AND (u.username=? COLLATE NOCASE OR h.student_number=? COLLATE NOCASE OR p.volunteer_number=? COLLATE NOCASE)
		ORDER BY u.id LIMIT 1`, number, number, volunteer).Scan(&person.ID, &person.Name, &person.StudentNumber, &person.VolunteerNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	conflict := !strings.EqualFold(person.StudentNumber, number) || !strings.EqualFold(person.VolunteerNumber, volunteer)
	return &person, conflict, nil
}

// ActivityDetail returns only authorized participant records and invitation metadata.
func (s *Store) ActivityDetail(ctx context.Context, who school.Actor, taskID int32) (school.ActivityDetail, error) {
	result := school.ActivityDetail{Records: []school.ActivityParticipant{}}
	activity, owner, delegate, hidden, deleted, err := readActivity(ctx, s.db, taskID)
	if err != nil {
		return result, err
	}
	manager := activityManager(who, owner)
	full := manager || (who.Role == "student" && delegate == who.ID)
	if (hidden || deleted) && !full {
		var own bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=?)", taskID, who.ID).Scan(&own); err != nil {
			return result, err
		}
		if !own {
			return result, school.ErrForbidden
		}
	}
	result.Activity, result.CanViewRoster = activity, full
	result.CanAdd, result.CanInvite = full && !deleted, manager && !deleted
	if activity.PositionsEnabled {
		viewer := int32(0)
		if who.Role == "student" {
			viewer = who.ID
		}
		if result.Activity.Positions, err = loadTaskPositions(ctx, s.db, taskID, viewer); err != nil {
			return result, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,e.student_id,COALESCE(NULLIF(u.nickname,''),u.username),
		CASE WHEN d.user_id IS NOT NULL THEN d.username WHEN h.user_id IS NOT NULL THEN COALESCE(h.student_number,'') ELSE u.username END,
		COALESCE(d.volunteer_number,p.volunteer_number,''),COALESCE(p.phone,''),COALESCE(e.check_in,t.starts_at),
		COALESCE(e.check_out,''),COALESCE(c.minutes,e.requested_minutes,t.estimated_minutes),e.status,e.signature IS NOT NULL,e.signature_required=1,
		e.id IN (`+archivedRecords+`),COALESCE(e.entered_by,0),COALESCE((SELECT p.name FROM school_task_position p WHERE p.id=e.position_id),'')
		FROM school_enrollment e JOIN school_task t ON t.id=e.task_id JOIN user u ON u.id=e.student_id
		LEFT JOIN school_profile p ON p.user_id=u.id LEFT JOIN school_historical_student h ON h.user_id=u.id
		LEFT JOIN school_deleted_account d ON d.user_id=u.id LEFT JOIN school_credit c ON c.enrollment_id=e.id
		WHERE e.task_id=? AND (? OR e.student_id=?) ORDER BY e.check_in,e.id`, taskID, full, who.ID)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry school.ActivityParticipant
		var locked bool
		var enteredBy int32
		entry.Kind = "enrollment"
		if err := rows.Scan(&entry.ID, &entry.StudentID, &entry.Name, &entry.StudentNumber, &entry.VolunteerNumber,
			&entry.Phone, &entry.CheckIn, &entry.CheckOut, &entry.Minutes, &entry.Status, &entry.HasSignature, &entry.SignatureRequired, &locked, &enteredBy, &entry.Position); err != nil {
			return result, err
		}
		entry.CanReview = (!locked || who.Role == "admin") && entry.Status == "submitted" && (manager || (full && enteredBy == 0 && entry.StudentID != who.ID))
		entry.CanEdit = manager && (!locked || who.Role == "admin")
		if entry.CheckOut == "" {
			stamp, err := time.Parse(time.RFC3339, entry.CheckIn)
			if err != nil {
				return result, err
			}
			entry.CheckOut = stamp.Add(time.Duration(entry.Minutes) * time.Minute).Format(time.RFC3339)
		}
		result.Records = append(result.Records, entry)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if err := rows.Close(); err != nil {
		return result, err
	}
	if !full {
		return result, nil
	}
	requests, err := s.db.QueryContext(ctx, `SELECT id,name,student_number,volunteer_number,phone,check_in,check_out,minutes,state,
		COALESCE((SELECT p.name FROM school_task_position p WHERE p.id=school_invitation_submission.position_id),'')
		FROM school_invitation_submission WHERE task_id=? AND state<>'approved' ORDER BY id`, taskID)
	if err != nil {
		return result, err
	}
	defer requests.Close()
	first := len(result.Records)
	for requests.Next() {
		entry := school.ActivityParticipant{Kind: "invitation", HasSignature: true}
		if err := requests.Scan(&entry.ID, &entry.Name, &entry.StudentNumber, &entry.VolunteerNumber, &entry.Phone,
			&entry.CheckIn, &entry.CheckOut, &entry.Minutes, &entry.Status, &entry.Position); err != nil {
			return result, err
		}
		entry.CanReview = manager && entry.Status == "pending"
		entry.CanEdit = manager
		result.Records = append(result.Records, entry)
	}
	if err := requests.Err(); err != nil {
		return result, err
	}
	if err := requests.Close(); err != nil {
		return result, err
	}
	for i := first; i < len(result.Records); i++ {
		entry := &result.Records[i]
		if entry.CanReview {
			entry.Match, entry.IdentityConflict, err = participantIdentity(ctx, s.db, entry.StudentNumber, entry.VolunteerNumber)
			if err != nil {
				return result, err
			}
		}
	}
	if result.CanInvite {
		var invitation school.ActivityInvitation
		err := s.db.QueryRowContext(ctx, `SELECT id,expires_at FROM school_activity_invitation
			WHERE task_id=? AND revoked_at IS NULL AND julianday(expires_at)>julianday('now') ORDER BY id DESC LIMIT 1`, taskID).Scan(&invitation.ID, &invitation.ExpiresAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return result, err
		}
		if err == nil {
			result.Invitation = &invitation
		}
	}
	return result, nil
}

// CreateActivityInvitation replaces previous invitations without deleting their submissions.
func (s *Store) CreateActivityInvitation(ctx context.Context, who school.Actor, taskID int32, hash string, deadline time.Time) (school.ActivityInvitation, error) {
	result := school.ActivityInvitation{ExpiresAt: deadline.UTC().Format(time.RFC3339)}
	if len(hash) != 64 || !deadline.After(time.Now()) {
		return result, school.ErrInvalid
	}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		_, owner, _, _, deleted, err := readActivity(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if deleted || !activityManager(who, owner) {
			return school.ErrForbidden
		}
		if _, err := tx.ExecContext(ctx, "UPDATE school_activity_invitation SET revoked_at=? WHERE task_id=? AND revoked_at IS NULL", now(), taskID); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `INSERT INTO school_activity_invitation(task_id,token_hash,expires_at,created_by) VALUES(?,?,?,?) RETURNING id`,
			taskID, hash, result.ExpiresAt, who.ID).Scan(&result.ID)
	})
	return result, err
}

// CloseActivityInvitation prevents any further submission through this activity's links.
func (s *Store) CloseActivityInvitation(ctx context.Context, who school.Actor, taskID int32) error {
	return s.transact(ctx, func(tx *sql.Tx) error {
		_, owner, _, _, _, err := readActivity(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if !activityManager(who, owner) {
			return school.ErrForbidden
		}
		_, err = tx.ExecContext(ctx, "UPDATE school_activity_invitation SET revoked_at=? WHERE task_id=? AND revoked_at IS NULL", now(), taskID)
		return err
	})
}

func invitationTask(ctx context.Context, db activityReader, hash string) (int32, int32, string, error) {
	var id, taskID int32
	var expires string
	err := db.QueryRowContext(ctx, `SELECT i.id,i.task_id,i.expires_at FROM school_activity_invitation i JOIN school_task t ON t.id=i.task_id
		WHERE i.token_hash=? AND i.revoked_at IS NULL AND julianday(i.expires_at)>julianday('now') AND t.deleted_at IS NULL`, hash).Scan(&id, &taskID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = school.InvalidInput("填写链接已失效或关闭，请联系活动老师")
	}
	return id, taskID, expires, err
}

// InvitationForm exposes no participant names, phone numbers, or signatures.
func (s *Store) InvitationForm(ctx context.Context, hash string) (school.InvitationForm, error) {
	var result school.InvitationForm
	_, taskID, expires, err := invitationTask(ctx, s.db, hash)
	if err != nil {
		return result, err
	}
	activity, _, _, _, _, err := readActivity(ctx, s.db, taskID)
	result.Activity, result.ExpiresAt = activity, expires
	if err != nil || !activity.PositionsEnabled {
		return result, err
	}
	result.Activity.Positions, err = loadInvitationPositions(ctx, s.db, taskID)
	return result, err
}

// loadInvitationPositions counts approved enrollments and pending applications as taken.
func loadInvitationPositions(ctx context.Context, db positionQuerier, taskID int32) ([]school.TaskPosition, error) {
	rows, err := db.QueryContext(ctx, `SELECT p.id,p.name,p.starts_at,p.ends_at,p.minutes,p.capacity,
		(SELECT COUNT(*) FROM school_enrollment e WHERE e.position_id=p.id) +
		(SELECT COUNT(*) FROM school_invitation_submission x WHERE x.position_id=p.id AND x.state='pending')
		FROM school_task_position p WHERE p.task_id=? AND p.deleted_at IS NULL ORDER BY p.sort_order,p.id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	positions := make([]school.TaskPosition, 0)
	for rows.Next() {
		var p school.TaskPosition
		if err := rows.Scan(&p.ID, &p.Name, &p.StartsAt, &p.EndsAt, &p.Minutes, &p.Capacity, &p.Claimed); err != nil {
			return nil, err
		}
		positions = append(positions, p)
	}
	return positions, rows.Err()
}

// invitationPosition returns one active slot and its reservations excluding the reviewed application.
func invitationPosition(ctx context.Context, tx *sql.Tx, taskID, positionID, excludeSubmission int32) (school.TaskPosition, error) {
	var p school.TaskPosition
	err := tx.QueryRowContext(ctx, `SELECT p.id,p.name,p.starts_at,p.ends_at,p.minutes,p.capacity,
		(SELECT COUNT(*) FROM school_enrollment e WHERE e.position_id=p.id) +
		(SELECT COUNT(*) FROM school_invitation_submission x WHERE x.position_id=p.id AND x.state='pending' AND x.id<>?)
		FROM school_task_position p WHERE p.id=? AND p.task_id=? AND p.deleted_at IS NULL`,
		excludeSubmission, positionID, taskID).Scan(&p.ID, &p.Name, &p.StartsAt, &p.EndsAt, &p.Minutes, &p.Capacity, &p.Claimed)
	return p, err
}

// SubmitInvitation records an untrusted application without creating an account or awarding hours.
func (s *Store) SubmitInvitation(ctx context.Context, hash string, input school.InvitationSubmission) (int32, error) {
	input.Name, input.StudentNumber = strings.TrimSpace(input.Name), strings.TrimSpace(input.StudentNumber)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 40 || len(input.StudentNumber) < 1 || len(input.StudentNumber) > 40 ||
		strings.Trim(input.StudentNumber, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-_") != "" || len(input.Signature) == 0 || len(input.Signature) > 40<<10 {
		return 0, school.ErrInvalid
	}
	var err error
	input.VolunteerNumber, err = school.NormalizeVolunteerNumber(input.VolunteerNumber)
	if err != nil {
		return 0, err
	}
	input.Phone, err = school.NormalizePhone(input.Phone)
	if err != nil {
		return 0, err
	}
	if input.Minutes < 1 || input.Minutes > 1440 {
		return 0, school.ErrInvalid
	}
	var id int32
	err = s.transact(ctx, func(tx *sql.Tx) error {
		inviteID, taskID, _, err := invitationTask(ctx, tx, hash)
		if err != nil {
			return err
		}
		activity, _, _, _, _, err := readActivity(ctx, tx, taskID)
		if err != nil {
			return err
		}
		var position school.TaskPosition
		if activity.PositionsEnabled {
			if input.PositionID == 0 {
				return school.InvalidInput("请选择岗位")
			}
			position, err = invitationPosition(ctx, tx, taskID, input.PositionID, 0)
			if errors.Is(err, sql.ErrNoRows) {
				return school.InvalidInput("所选岗位无效，请刷新后重新选择")
			}
			if err != nil {
				return err
			}
			if position.Claimed >= position.Capacity {
				return school.InvalidInput("所选岗位名额已满，请选择其他岗位")
			}
			input.CheckIn, input.CheckOut, input.Minutes = position.StartsAt, position.EndsAt, position.Minutes
		} else if input.PositionID != 0 {
			return school.ErrInvalid
		}
		in, out, err := participationTimes(ctx, tx, taskID, 0, 0, input.CheckIn, input.CheckOut)
		if err != nil {
			return err
		}
		start, _ := time.Parse(time.RFC3339, in)
		end, _ := time.Parse(time.RFC3339, out)
		if input.Minutes < 1 || input.Minutes > 1440 || int32(end.Sub(start)/time.Minute) != input.Minutes {
			return school.InvalidInput("签到签退时间与申请时长不一致")
		}
		var duplicate bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM school_invitation_submission x JOIN school_task t ON t.id=x.task_id
			WHERE x.task_id=? AND (x.student_number=? COLLATE NOCASE OR x.volunteer_number=? COLLATE NOCASE) AND x.state<>'rejected'
			AND (t.allow_repeat=0 OR (julianday(x.check_in)<julianday(?) AND julianday(x.check_out)>julianday(?))))`,
			taskID, input.StudentNumber, input.VolunteerNumber, out, in).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return school.InvalidInput("已有相同或时间重叠的填写记录，请联系老师核对")
		}
		return tx.QueryRowContext(ctx, `INSERT INTO school_invitation_submission(invitation_id,task_id,position_id,name,student_number,volunteer_number,phone,check_in,check_out,minutes,signature,created_at)
			VALUES(?,?,NULLIF(?,0),?,?,?,?,?,?,?,?,?) RETURNING id`, inviteID, taskID, position.ID, input.Name, input.StudentNumber, input.VolunteerNumber, input.Phone, in, out, input.Minutes, input.Signature, now()).Scan(&id)
	})
	return id, err
}

// ReviewInvitation approves one participation exactly once after explicit identity confirmation.
func (s *Store) ReviewInvitation(ctx context.Context, who school.Actor, taskID, id int32, review school.InvitationReview) error {
	return s.transact(ctx, func(tx *sql.Tx) error {
		activity, owner, _, _, _, err := readActivity(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if !activityManager(who, owner) {
			return school.ErrForbidden
		}
		var input school.InvitationSubmission
		err = tx.QueryRowContext(ctx, `SELECT COALESCE(position_id,0),name,student_number,volunteer_number,phone,signature FROM school_invitation_submission
			WHERE id=? AND task_id=? AND state='pending'`, id, taskID).Scan(&input.PositionID, &input.Name, &input.StudentNumber, &input.VolunteerNumber, &input.Phone, &input.Signature)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		if !review.Approve {
			_, err := tx.ExecContext(ctx, "UPDATE school_invitation_submission SET state='rejected',reviewed_by=?,reviewed_at=? WHERE id=?", who.ID, now(), id)
			return err
		}
		var position school.TaskPosition
		if activity.PositionsEnabled {
			if input.PositionID == 0 {
				return school.InvalidInput("该记录未选择岗位，请退回后重新填写")
			}
			position, err = invitationPosition(ctx, tx, taskID, input.PositionID, id)
			if errors.Is(err, sql.ErrNoRows) {
				return school.InvalidInput("所选岗位已删除，请退回后重新选择")
			}
			if err != nil {
				return err
			}
			if position.Claimed >= position.Capacity {
				return school.InvalidInput("岗位名额已满，无法批准")
			}
			review.CheckIn, review.CheckOut, review.Minutes = position.StartsAt, position.EndsAt, position.Minutes
		} else if input.PositionID != 0 {
			return school.ErrConflict
		}
		match, conflict, err := participantIdentity(ctx, tx, input.StudentNumber, input.VolunteerNumber)
		if err != nil {
			return err
		}
		if conflict {
			return school.InvalidInput("学号或义工号与已有档案不一致，请核对后重新填写")
		}
		var studentID int32
		if match != nil {
			if review.StudentID != match.ID {
				return school.InvalidInput("请核对并明确确认关联已有学生档案")
			}
			studentID = match.ID
		} else {
			if review.StudentID != 0 {
				return school.ErrConflict
			}
			var occupied bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user WHERE username=? COLLATE NOCASE)", input.StudentNumber).Scan(&occupied); err != nil {
				return err
			}
			if occupied {
				return school.InvalidInput("学号已被其他账号使用，请联系管理员核对")
			}
			if err := registrationNumberAvailable(ctx, tx, input.StudentNumber, input.VolunteerNumber, "", 0); err != nil {
				return err
			}
			user, err := s.users.CreateUserTx(ctx, tx, &store.User{Username: "external-" + strings.ToLower(rand.Text()), Nickname: input.Name, Role: store.RoleUser, RowStatus: store.Archived})
			if err != nil {
				return err
			}
			studentID = user.ID
			if _, err := tx.ExecContext(ctx, "UPDATE user SET row_status='ARCHIVED' WHERE id=?", studentID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_profile(user_id,role,volunteer_number,phone) VALUES(?,'student',?,?)", studentID, input.VolunteerNumber, input.Phone); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_historical_student(user_id,student_number) VALUES(?,?)", studentID, input.StudentNumber); err != nil {
				return err
			}
		}
		var duplicate bool
		if activity.PositionsEnabled {
			if activity.AllowRepeat {
				err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=? AND position_id=?)", taskID, studentID, position.ID).Scan(&duplicate)
			} else {
				err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=?)", taskID, studentID).Scan(&duplicate)
			}
		} else {
			err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_enrollment WHERE task_id=? AND student_id=? AND ?=0)", taskID, studentID, activity.AllowRepeat).Scan(&duplicate)
		}
		if err != nil {
			return err
		}
		if duplicate {
			return school.InvalidInput("该学生已有活动记录，请处理原记录，不能重复计入")
		}
		in, out, err := participationTimes(ctx, tx, taskID, studentID, 0, review.CheckIn, review.CheckOut)
		if err != nil {
			return err
		}
		start, _ := time.Parse(time.RFC3339, in)
		end, _ := time.Parse(time.RFC3339, out)
		if review.Minutes < 1 || review.Minutes > 1440 || int32(end.Sub(start)/time.Minute) != review.Minutes {
			return school.InvalidInput("签到签退时间与批准时长不一致")
		}
		var enrollmentID int32
		if err := tx.QueryRowContext(ctx, `INSERT INTO school_enrollment(task_id,student_id,position_id,status,reviewed_by,reviewed_at,signature,signature_required,check_in,check_out,repeat_entry,entered_by)
			VALUES(?,?,NULLIF(?,0),'approved',?,?,?,1,?,?,?,?) RETURNING id`, taskID, studentID, position.ID, who.ID, now(), input.Signature, in, out, activity.AllowRepeat, who.ID).Scan(&enrollmentID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO school_credit(enrollment_id,minutes) VALUES(?,?)", enrollmentID, review.Minutes); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE school_invitation_submission SET state='approved',reviewed_by=?,reviewed_at=?,enrollment_id=? WHERE id=?", who.ID, now(), enrollmentID, id)
		return err
	})
}

// ParticipantSignature reads a single signature only after applying the activity's roster permissions.
func (s *Store) ParticipantSignature(ctx context.Context, who school.Actor, taskID int32, kind string, id int32) ([]byte, error) {
	_, owner, delegate, _, _, err := readActivity(ctx, s.db, taskID)
	if err != nil {
		return nil, err
	}
	full := activityManager(who, owner) || (who.Role == "student" && delegate == who.ID)
	var signature []byte
	switch kind {
	case "enrollment":
		err = s.db.QueryRowContext(ctx, "SELECT signature FROM school_enrollment WHERE task_id=? AND id=? AND (? OR student_id=?)", taskID, id, full, who.ID).Scan(&signature)
	case "invitation":
		if !full {
			return nil, school.ErrForbidden
		}
		err = s.db.QueryRowContext(ctx, "SELECT signature FROM school_invitation_submission WHERE task_id=? AND id=?", taskID, id).Scan(&signature)
	default:
		return nil, school.ErrInvalid
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, school.ErrForbidden
	}
	return signature, err
}
