package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestDeleteParticipantRemovesRecordAndNotifiesStudent(t *testing.T) {
	s, _, _, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes)
		VALUES (1,?,'社区服务','说明','书院','2026-12-01T01:00:00Z','2026-11-30T01:00:00Z',10,60)`, teacher.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_enrollment(id,task_id,student_id,status,requested_minutes,check_in,check_out)
		VALUES (10,1,?,'approved',90,'2026-12-01T01:00:00Z','2026-12-01T02:30:00Z')`, student.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_credit VALUES(10,90);
		INSERT INTO school_proof VALUES('proof-delete',10,'image/png',10);
		INSERT INTO school_hours_export(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json)
		VALUES (1,'2026-12-01','2026-12-31','老师','管理员',?,'2026-12-02T00:00:00Z',1,1,15,'[]');
		INSERT INTO school_hours_export_item VALUES(1,10,1);
		INSERT INTO school_review_revocation(enrollment_id,review_revision,status,minutes,review_reason,revoked_by,revoked_at)
		VALUES (10,1,'approved',90,'调整',?,'2026-12-02T00:00:00Z');
		INSERT INTO school_credit_adjustment(enrollment_id,old_minutes,new_minutes,reason,changed_by,changed_at)
		VALUES (10,60,90,'补录',?,'2026-12-02T00:00:00Z');`, teacher.ID, teacher.ID, teacher.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_activity_invitation(id,task_id,token_hash,expires_at,created_by)
		VALUES (5,1,'invite-hash','2027-01-01T00:00:00Z',?);
		INSERT INTO school_invitation_submission(id,invitation_id,task_id,name,student_number,volunteer_number,phone,check_in,check_out,minutes,signature,state,created_at,enrollment_id)
		VALUES (20,5,1,'张三','20240001','20240001','13800138000','2026-12-01T01:00:00Z','2026-12-01T02:30:00Z',90,x'00','approved','2026-12-01T00:00:00Z',10);`, teacher.ID)
	require.NoError(t, err)

	proofs, err := s.DeleteParticipant(ctx, teacher, 1, "enrollment", 10)
	require.NoError(t, err)
	require.Equal(t, []string{"proof-delete"}, proofs)
	for _, table := range []string{"school_hours_export_item", "school_review_revocation", "school_credit_adjustment", "school_proof", "school_credit", "school_invitation_submission"} {
		var count int
		require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE enrollment_id=?", 10).Scan(&count), table)
		require.Zero(t, count, table)
	}
	var count int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_enrollment WHERE id=10").Scan(&count))
	require.Zero(t, count)

	items, err := s.TodoItems(ctx, student)
	require.NoError(t, err)
	var notice school.Todo
	for _, item := range items {
		if item.Kind == "notice" {
			notice = item
		}
	}
	require.NotEmpty(t, notice.Key)
	require.Contains(t, notice.Detail, "活动「社区服务」的参与记录已被老师删除")
	require.Contains(t, notice.Detail, "1.5 小时工时已一并撤销")
	require.Equal(t, int32(1), notice.Entries[0].TaskID)

	require.NoError(t, s.MarkTodosRead(ctx, student, []school.TodoReceipt{{Key: notice.Key, Version: notice.Version}}))
	items, err = s.TodoItems(ctx, student)
	require.NoError(t, err)
	for _, item := range items {
		require.NotEqual(t, "notice", item.Kind)
	}
	var readAt string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COALESCE(read_at,'') FROM school_notice").Scan(&readAt))
	require.NotEmpty(t, readAt)
}

func TestDeleteParticipantChecksManagerAndInvitationState(t *testing.T) {
	s, _, root, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, `INSERT INTO school_task(id,teacher_id,title,description,location,starts_at,deadline,capacity,estimated_minutes)
		VALUES (1,?,'教师活动','说明','书院','2026-12-01T01:00:00Z','2026-11-30T01:00:00Z',10,60),
		(2,?,'管理员活动','说明','书院','2026-12-01T01:00:00Z','2026-11-30T01:00:00Z',10,60)`, teacher.ID, root.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_enrollment(id,task_id,student_id,status) VALUES (10,1,?,'claimed'),(11,2,?,'claimed')`, student.ID, student.ID)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO school_activity_invitation(id,task_id,token_hash,expires_at,created_by)
		VALUES (5,1,'invite-hash','2027-01-01T00:00:00Z',?);
		INSERT INTO school_invitation_submission(id,invitation_id,task_id,name,student_number,volunteer_number,phone,check_in,check_out,minutes,signature,state,created_at)
		VALUES (20,5,1,'李四','20240002','20240002','13800138001','2026-12-01T01:00:00Z','2026-12-01T02:00:00Z',60,x'00','pending','2026-12-01T00:00:00Z');`, teacher.ID)
	require.NoError(t, err)

	require.ErrorIs(t, func() error { _, err := s.DeleteParticipant(ctx, teacher, 2, "enrollment", 11); return err }(), school.ErrForbidden)
	_, err = s.DeleteParticipant(ctx, teacher, 1, "invitation", 20)
	require.NoError(t, err)
	var count int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_invitation_submission WHERE id=20").Scan(&count))
	require.Zero(t, count)
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_notice").Scan(&count))
	require.Zero(t, count)
	_, err = s.DeleteParticipant(ctx, teacher, 1, "invitation", 20)
	require.ErrorIs(t, err, school.ErrConflict)
}
