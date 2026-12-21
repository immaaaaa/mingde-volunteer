package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestDirectImportAdjustsApprovedRecordWithoutDuplicatingCredit(t *testing.T) {
	for _, state := range []string{"pending", "archived"} {
		t.Run(state, func(t *testing.T) {
			s, _, admin, teacher, student := schoolChangesFixture(t)
			ctx := t.Context()
			who := teacher
			if state == "archived" {
				who = admin
			}
			result, err := s.ImportHours(ctx, teacher, school.DirectHoursBatch{Title: "原活动", Description: "原活动说明", StartsAt: "2099-01-02T00:00:00Z", EstimatedMinutes: 60, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60}}})
			require.NoError(t, err)
			var id, revision int32
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT id,review_revision FROM school_enrollment WHERE task_id=?", result.TaskID).Scan(&id, &revision))
			_, err = s.db.ExecContext(ctx, "UPDATE school_enrollment SET signature=?,description='原提交说明' WHERE id=?", []byte("original-signature"), id)
			require.NoError(t, err)
			_, err = s.db.ExecContext(ctx, `INSERT INTO school_hours_export(id,start_date,end_date,proof_by,entered_by,created_by,created_at,record_count,student_count,hour_tenths,rows_json,state)
				VALUES(1,'2099-01-01','2099-01-31','','',?,'2099-02-01T00:00:00Z',1,1,10,'[]',?)`, admin.ID, state)
			require.NoError(t, err)
			_, err = s.db.ExecContext(ctx, "INSERT INTO school_hours_export_item VALUES(1,?,1)", id)
			require.NoError(t, err)
			entry := school.DirectHoursEntry{StudentID: student.ID, Minutes: 125, Revision: revision, ExpectedStatus: "approved", Choice: "replace", CheckIn: "2099-01-02T00:05:00Z", CheckOut: "2099-01-02T02:10:00Z"}
			batch := school.DirectHoursBatch{TaskID: result.TaskID, Entries: []school.DirectHoursEntry{entry}}
			if state == "archived" {
				_, err = s.ImportHours(ctx, teacher, batch)
				require.ErrorIs(t, err, school.ErrForbidden)
			}
			updated, err := s.ImportHours(ctx, who, batch)
			require.NoError(t, err)
			require.Empty(t, updated.Failed)
			require.Equal(t, []int32{student.ID}, updated.Imported)
			var minutes, records, credits, adjustments int
			var signature []byte
			var description, in, out, invalidated string
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT c.minutes,e.signature,e.description,e.check_in,e.check_out FROM school_enrollment e JOIN school_credit c ON c.enrollment_id=e.id WHERE e.id=?", id).Scan(&minutes, &signature, &description, &in, &out))
			require.Equal(t, 125, minutes)
			require.Equal(t, []byte("original-signature"), signature)
			require.Equal(t, "原提交说明", description)
			require.Equal(t, entry.CheckIn, in)
			require.Equal(t, entry.CheckOut, out)
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_enrollment").Scan(&records))
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit").Scan(&credits))
			require.Equal(t, 1, records)
			require.Equal(t, 1, credits)
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM school_credit_adjustment WHERE enrollment_id=? AND old_minutes=60 AND new_minutes=125", id).Scan(&adjustments))
			require.Equal(t, 1, adjustments)
			require.NoError(t, s.db.QueryRowContext(ctx, "SELECT invalidated_at FROM school_hours_export WHERE id=1").Scan(&invalidated))
			require.NotEmpty(t, invalidated)
			updated, err = s.ImportHours(ctx, who, batch)
			require.NoError(t, err)
			require.Contains(t, updated.Failed, student.ID, "stale confirmation must not overwrite a later change")
			batch.Entries[0].Choice = "skip"
			updated, err = s.ImportHours(ctx, who, batch)
			require.NoError(t, err)
			require.Empty(t, updated.Failed, "keeping an approved record must succeed")
		})
	}
}
