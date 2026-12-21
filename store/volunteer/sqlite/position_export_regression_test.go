package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

func TestPositionChangesInvalidateExports(t *testing.T) {
	for _, operation := range []string{"edit-position", "move-position", "delete-participant"} {
		for _, batchState := range []string{"pending", "archived"} {
			t.Run(operation+"/"+batchState, func(t *testing.T) {
				s, base, admin, teacher, student := schoolChangesFixture(t)
				ctx := t.Context()
				task := school.Task{Title: "audit", Description: "audit", Location: "school", Deadline: "2030-04-30T00:00:00Z", PositionsEnabled: true,
					Positions: []school.TaskPosition{{Name: "slot", StartsAt: "2030-05-01T01:00:00Z", EndsAt: "2030-05-01T03:00:00Z", Capacity: 5}}}
				_, err := s.SaveTask(ctx, teacher, task, nil, nil)
				require.NoError(t, err)
				var taskID int32
				require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
				task = findTask(t, s, teacher, taskID)
				require.NoError(t, s.ClaimPosition(ctx, student, taskID, task.Positions[0].ID, []byte("sig")))
				var enrollmentID int32
				require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment WHERE task_id=?", taskID).Scan(&enrollmentID))
				_, err = s.Submit(ctx, student, enrollmentID, "done", nil)
				require.NoError(t, err)
				require.NoError(t, s.Review(ctx, teacher, enrollmentID, true, 120, ""))
				other, err := base.CreateUser(ctx, &store.User{Username: "export-other", Role: store.RoleUser})
				require.NoError(t, err)
				_, err = s.db.ExecContext(ctx, "INSERT INTO school_profile(user_id,role) VALUES (?,'student')", other.ID)
				require.NoError(t, err)
				otherStudent := school.Actor{ID: other.ID, Role: "student"}
				require.NoError(t, s.ClaimPosition(ctx, otherStudent, taskID, task.Positions[0].ID, []byte("sig")))
				var otherEnrollment int32
				require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id FROM school_enrollment WHERE task_id=? AND student_id=?", taskID, other.ID).Scan(&otherEnrollment))
				_, err = s.Submit(ctx, otherStudent, otherEnrollment, "done", nil)
				require.NoError(t, err)
				require.NoError(t, s.Review(ctx, teacher, otherEnrollment, true, 120, ""))
				_, err = s.db.ExecContext(ctx, `INSERT INTO school_hours_export(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json)
    VALUES(999,'2030-05-01','2030-05-31','teacher','teacher',?,'2030-05-02T00:00:00Z',2,2,40,'[]')`, teacher.ID)
				require.NoError(t, err)
				_, err = s.db.ExecContext(ctx, `INSERT INTO school_hours_export_item(export_id,enrollment_id,active) VALUES(999,?,1),(999,?,1)`, enrollmentID, otherEnrollment)
				require.NoError(t, err)
				_, err = s.db.ExecContext(ctx, "UPDATE school_hours_export SET state=? WHERE id=999", batchState)
				require.NoError(t, err)
				if batchState == "archived" {
					require.False(t, findTask(t, s, teacher, taskID).CanEdit)
					require.True(t, findTask(t, s, admin, taskID).CanEdit)
					_, err = s.SaveTask(ctx, teacher, task, nil, nil)
					require.ErrorIs(t, err, school.ErrForbidden)
					require.ErrorIs(t, s.DeleteTask(ctx, teacher, taskID), school.ErrForbidden)
					require.ErrorIs(t, s.SetTaskHidden(ctx, teacher, taskID, true), school.ErrForbidden)
					_, err = s.DeleteParticipant(ctx, teacher, taskID, "enrollment", enrollmentID)
					require.ErrorIs(t, err, school.ErrForbidden)
					detail, err := s.ActivityDetail(ctx, teacher, taskID)
					require.NoError(t, err)
					require.False(t, detail.Records[0].CanEdit)
					require.ErrorIs(t, s.SetAttendance(ctx, teacher, enrollmentID, "2030-05-01T01:00:00Z", "2030-05-01T03:00:00Z"), school.ErrForbidden)
					records, err := s.HoursRecords(ctx, teacher, true)
					require.NoError(t, err)
					require.Len(t, records, 2)
					require.False(t, records[0].CanRevokeReview)
					require.ErrorIs(t, s.EditParticipantTimes(ctx, teacher, taskID, "enrollment", enrollmentID, school.ParticipantTimeEdit{Minutes: 120}), school.ErrForbidden)
					teacher = admin
				}
				if operation != "delete-participant" {
					expectedMinutes := 60
					task.Positions[0].EndsAt = "2030-05-01T02:00:00Z"
					if operation == "move-position" {
						task.Positions[0].StartsAt = "2030-05-01T02:00:00Z"
						task.Positions[0].EndsAt = "2030-05-01T04:00:00Z"
						expectedMinutes = 120
					}
					_, err = s.SaveTask(ctx, teacher, task, nil, nil)
					require.NoError(t, err)
					var minutes int
					require.NoError(t, s.db.QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", enrollmentID).Scan(&minutes))
					require.Equal(t, expectedMinutes, minutes)
					var revision, adjustments int
					require.NoError(t, s.db.QueryRowContext(ctx, "SELECT review_revision FROM school_enrollment WHERE id=?", enrollmentID).Scan(&revision))
					require.Equal(t, 2, revision)
					require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit_adjustment WHERE enrollment_id=? AND changed_by=? AND old_minutes=120 AND new_minutes=?", enrollmentID, teacher.ID, expectedMinutes).Scan(&adjustments))
					require.Equal(t, 1, adjustments)
				} else {
					_, err = s.DeleteParticipant(ctx, teacher, taskID, "enrollment", enrollmentID)
					require.NoError(t, err)
				}
				var state, invalidated string
				require.NoError(t, s.db.QueryRowContext(ctx, "SELECT state,invalidated_at FROM school_hours_export WHERE id=999").Scan(&state, &invalidated))
				t.Logf("after %s: export state=%s invalidated_at=%q", operation, state, invalidated)
				if batchState == "pending" {
					require.Equal(t, "restored", state)
					_, _, err = s.HoursExportDownload(ctx, teacher, 999)
					require.Error(t, err)
					require.Error(t, s.ArchiveHoursExport(ctx, teacher, 999))
				} else {
					require.Equal(t, "archived", state)
					_, _, err = s.HoursExportDownload(ctx, teacher, 999)
					require.NoError(t, err)
				}
				require.NotEmpty(t, invalidated)
				var active int
				require.NoError(t, s.db.QueryRowContext(ctx, "SELECT active FROM school_hours_export_item WHERE export_id=999 AND enrollment_id=?", otherEnrollment).Scan(&active))
				if batchState == "pending" {
					require.Zero(t, active, "all remaining records must be released for re-export")
				} else {
					require.Equal(t, 1, active, "archived records must remain reserved")
				}
			})
		}
	}
}

func TestStudentClaimRespectsInvitationReservation(t *testing.T) {
	for _, action := range []string{"reject", "delete", "approve"} {
		t.Run(action, func(t *testing.T) {
			s, _, _, teacher, student := schoolChangesFixture(t)
			ctx := t.Context()
			task := school.Task{Title: "audit", Description: "audit", Location: "school", Deadline: "2030-04-30T00:00:00Z", PositionsEnabled: true, Positions: []school.TaskPosition{{Name: "slot", StartsAt: "2030-05-01T01:00:00Z", EndsAt: "2030-05-01T03:00:00Z", Capacity: 1}}}
			_, err := s.SaveTask(ctx, teacher, task, nil, nil)
			require.NoError(t, err)
			var taskID int32
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT max(id) FROM school_task").Scan(&taskID))
			task = findTask(t, s, teacher, taskID)
			_, err = s.CreateActivityInvitation(ctx, teacher, taskID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", time.Now().Add(time.Hour))
			require.NoError(t, err)
			submissionID, err := s.SubmitInvitation(ctx, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", school.InvitationSubmission{PositionID: task.Positions[0].ID, Name: "guest", StudentNumber: "A0001", VolunteerNumber: "V0001", Phone: "13800138001", CheckIn: task.Positions[0].StartsAt, CheckOut: task.Positions[0].EndsAt, Minutes: 120, Signature: []byte("sig")})
			require.NoError(t, err)
			err = s.ClaimPosition(ctx, student, taskID, task.Positions[0].ID, []byte("sig"))
			require.ErrorIs(t, err, school.ErrConflict)
			view := findTask(t, s, student, taskID)
			require.EqualValues(t, 1, view.Positions[0].Claimed)
			require.False(t, view.CanClaim)
			if action == "approve" {
				require.NoError(t, s.ReviewInvitation(ctx, teacher, taskID, submissionID, school.InvitationReview{Approve: true}))
				require.ErrorIs(t, s.ClaimPosition(ctx, student, taskID, task.Positions[0].ID, []byte("sig")), school.ErrConflict)
				return
			}
			if action == "delete" {
				_, err = s.DeleteParticipant(ctx, teacher, taskID, "invitation", submissionID)
				require.NoError(t, err)
			} else {
				require.NoError(t, s.ReviewInvitation(ctx, teacher, taskID, submissionID, school.InvitationReview{Approve: false}))
			}
			require.NoError(t, s.ClaimPosition(ctx, student, taskID, task.Positions[0].ID, []byte("sig")))
			_, err = s.SubmitInvitation(ctx, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", school.InvitationSubmission{PositionID: task.Positions[0].ID, Name: "guest", StudentNumber: "A0001", VolunteerNumber: "V0001", Phone: "13800138001", CheckIn: task.Positions[0].StartsAt, CheckOut: task.Positions[0].EndsAt, Minutes: 120, Signature: []byte("sig")})
			require.ErrorContains(t, err, "名额已满")
		})
	}
}
