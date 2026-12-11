package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	school "github.com/usememos/memos/store/volunteer"
)

func TestRegistrationWindowApprovalExpiryCancelAndPersistence(t *testing.T) {
	s, base, admin, teacher, student := schoolChangesFixture(t)
	ctx := t.Context()
	registration := func(name, number string) school.Registration {
		return school.Registration{Username: name, Name: name, VolunteerNumber: number, Phone: "13800138000", Hash: "hashed-password"}
	}
	initial, err := s.RegistrationWindow(ctx, admin)
	require.NoError(t, err)
	require.Zero(t, initial.RemainingSeconds)
	approved, err := s.RegisterStudent(ctx, registration("before-window", "R001"))
	require.NoError(t, err)
	require.False(t, approved)
	require.ErrorIs(t, s.SetRegistrationWindow(ctx, student, time.Hour), school.ErrForbidden)
	require.ErrorIs(t, s.SetRegistrationWindow(ctx, student, 0), school.ErrForbidden)
	_, err = s.RegistrationWindow(ctx, student)
	require.ErrorIs(t, err, school.ErrForbidden)
	require.NoError(t, s.SetRegistrationWindow(ctx, teacher, time.Hour))
	teacherWindow, err := s.RegistrationWindow(ctx, teacher)
	require.NoError(t, err)
	require.InDelta(t, 3600, teacherWindow.RemainingSeconds, 2)
	approved, err = s.RegisterStudent(ctx, registration("teacher-window", "R000"))
	require.NoError(t, err)
	require.True(t, approved)
	var teacherReviewer int32
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT reviewed_by FROM school_registration WHERE username='teacher-window'").Scan(&teacherReviewer))
	require.Equal(t, teacher.ID, teacherReviewer)
	require.NoError(t, s.SetRegistrationWindow(ctx, teacher, 0))
	require.ErrorIs(t, s.SetRegistrationWindow(ctx, admin, -time.Hour), school.ErrInvalid)
	require.ErrorIs(t, s.SetRegistrationWindow(ctx, admin, time.Second), school.ErrInvalid)
	require.NoError(t, s.SetRegistrationWindow(ctx, admin, time.Hour))
	active, err := s.RegistrationWindow(ctx, admin)
	require.NoError(t, err)
	require.InDelta(t, 3600, active.RemainingSeconds, 2)
	s, err = Open(ctx, base)
	require.NoError(t, err)
	afterReopen, err := s.RegistrationWindow(ctx, admin)
	require.NoError(t, err)
	require.Equal(t, active.ExpiresAt, afterReopen.ExpiresAt)
	approved, err = s.RegisterStudent(ctx, registration("in-window", "R002"))
	require.NoError(t, err)
	require.True(t, approved)
	var status, hash, phone, number string
	var reviewedBy int32
	require.NoError(t, s.db.QueryRowContext(ctx, `SELECT r.state,r.reviewed_by,u.password_hash,p.phone,p.volunteer_number
		FROM school_registration r JOIN user u ON u.username=r.username JOIN school_profile p ON p.user_id=u.id
		WHERE r.username='in-window'`).Scan(&status, &reviewedBy, &hash, &phone, &number))
	require.Equal(t, "approved", status)
	require.Equal(t, admin.ID, reviewedBy)
	require.Equal(t, "hashed-password", hash)
	require.Equal(t, "13800138000", phone)
	require.Equal(t, "R002", number)
	pending, err := s.Registrations(ctx, admin)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.Equal(t, "before-window", pending[0].Username)
	_, err = s.RegisterStudent(ctx, registration("in-window", "R003"))
	require.Error(t, err)
	_, err = s.RegisterStudent(ctx, registration("duplicate-number", "R002"))
	require.Error(t, err)
	var count int
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user WHERE username='duplicate-number'").Scan(&count))
	require.Zero(t, count)

	_, err = s.db.ExecContext(ctx, "UPDATE school_registration_window SET expires_at=?", time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano))
	require.NoError(t, err)
	approved, err = s.RegisterStudent(ctx, registration("after-expiry", "R004"))
	require.NoError(t, err)
	require.False(t, approved)
	expired, err := s.RegistrationWindow(ctx, admin)
	require.NoError(t, err)
	require.Zero(t, expired.RemainingSeconds)
	require.NoError(t, s.SetRegistrationWindow(ctx, admin, 7*24*time.Hour))
	require.NoError(t, s.SetRegistrationWindow(ctx, admin, 0))
	approved, err = s.RegisterStudent(ctx, registration("after-cancel", "R005"))
	require.NoError(t, err)
	require.False(t, approved)
	pending, err = s.Registrations(ctx, admin)
	require.NoError(t, err)
	require.Len(t, pending, 3)
}
