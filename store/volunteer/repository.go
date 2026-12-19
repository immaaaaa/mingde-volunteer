package volunteer

import (
	"context"
	"time"
)

// Account identifies a user authenticated by the shared account system.
type Account struct {
	ID                    int32
	Username, DisplayName string
	Admin                 bool
}

// Repository is the school persistence boundary. Implementations must preserve
// atomic account approval, enrollment review and export reservation.
type Repository interface {
	ImportHistory(context.Context, Actor, []HistoryRow, bool) (HistoryPreview, error)
	ActivityDetail(context.Context, Actor, int32) (ActivityDetail, error)
	EditParticipantTimes(context.Context, Actor, int32, string, int32, ParticipantTimeEdit) error
	DeleteParticipant(context.Context, Actor, int32, string, int32) ([]string, error)
	PendingActivityInvitations(context.Context, Actor) ([]ActivityDetail, error)
	CreateActivityInvitation(context.Context, Actor, int32, string, time.Time) (ActivityInvitation, error)
	CloseActivityInvitation(context.Context, Actor, int32) error
	InvitationForm(context.Context, string) (InvitationForm, error)
	SubmitInvitation(context.Context, string, InvitationSubmission) (int32, error)
	ReviewInvitation(context.Context, Actor, int32, int32, InvitationReview) error
	ParticipantSignature(context.Context, Actor, int32, string, int32) ([]byte, error)
	TodoItems(context.Context, Actor) ([]Todo, error)
	TodoReadVersions(context.Context, Actor) (map[string]string, error)
	MarkTodosRead(context.Context, Actor, []TodoReceipt) error
	BackupDatabase(context.Context, string) error
	InspectBackupDatabase(context.Context, string) (BackupDatabaseInfo, error)
	BackupFileReferences(context.Context, string) ([]string, error)
	PrepareRestoreDatabase(context.Context, string) error
	RestoreDatabase(context.Context, string) error
	Identity(context.Context, Actor) (Identity, error)
	SwitchRole(context.Context, Actor, string) error
	ChangeRole(context.Context, Actor, int32, string) error
	ManagedAccounts(context.Context, Actor) ([]ManagedAccount, error)
	ManageAccount(ctx context.Context, actor Actor, id int32, promote bool) error
	ResetPassword(context.Context, Actor, int32, string) error
	RequestHours(context.Context, Actor, DirectHoursBatch) error
	Actor(context.Context, Account) (Actor, error)
	Register(context.Context, Registration) error
	RegisterStudent(context.Context, Registration) (bool, error)
	RegistrationWindow(context.Context, Actor) (RegistrationWindow, error)
	SetRegistrationWindow(context.Context, Actor, time.Duration) error
	CreateTeacher(context.Context, Actor, Registration) error
	ReviewRegistration(context.Context, Actor, int32, bool, string) error
	Registrations(context.Context, Actor) ([]Registration, error)
	VolunteerNumber(context.Context, Actor) (string, error)
	BindVolunteerNumber(context.Context, Actor, string) error
	StudentPhone(context.Context, Actor) (string, error)
	SetStudentPhone(context.Context, Actor, string) error
	TeacherProfile(context.Context, Actor) (TeacherProfile, error)
	UpdateTeacherProfile(context.Context, Actor, TeacherProfile) error
	ReviewerCandidates(context.Context, Actor) ([]ReviewerCandidate, error)
	SaveTask(context.Context, Actor, Task, []string, []TaskAttachment) ([]string, error)
	DeleteTask(context.Context, Actor, int32) error
	SetTaskHidden(context.Context, Actor, int32, bool) error
	Tasks(context.Context, Actor) ([]Task, error)
	ActivityDates(context.Context, Actor) ([]ActivityDate, error)
	TaskAttendance(context.Context, Actor, int32) (ActivityDate, []AttendanceEntry, error)
	MonthlyAttendance(context.Context, Actor, time.Time, time.Time) ([]MonthlyAttendanceEntry, error)
	Claim(context.Context, Actor, int32, []byte, ...string) error
	ClaimPosition(context.Context, Actor, int32, int32, []byte) error
	CancelClaim(context.Context, Actor, int32) error
	Submit(context.Context, Actor, int32, string, []Proof) ([]string, error)
	Review(context.Context, Actor, int32, bool, int32, string, ...string) error
	RevokeReview(ctx context.Context, actor Actor, enrollmentID, reviewRevision int32) error
	Enrollments(context.Context, Actor, bool) ([]Enrollment, error)
	Proof(context.Context, Actor, string) (Proof, error)
	HasProof(context.Context, string) (bool, error)
	TaskAttachment(context.Context, Actor, string) (TaskAttachment, error)
	HasTaskAttachment(context.Context, string) (bool, error)
	Image(context.Context, string, int32) (string, []byte, error)
	HoursRecords(context.Context, Actor, bool) ([]HourRecord, error)
	SetAttendance(context.Context, Actor, int32, string, string) error
	EnrollmentTimes(context.Context, Actor, int32) (string, string, error)
	SetAttendanceBatch(context.Context, Actor, []int32, string, string) error
	AdjustHours(context.Context, Actor, int32, int32, int32, string, ...bool) error
	AdjustHoursWithTimes(context.Context, Actor, int32, int32, int32, string, string, string) error
	EnterHours(context.Context, Actor, DirectHoursBatch) error
	ImportHours(context.Context, Actor, DirectHoursBatch) (DirectHoursResult, error)
	SignEnrollment(context.Context, Actor, int32, []byte) error
	HoursExportRepository
}

// HoursExportRepository stores reports and reserves their credits for later import.
type HoursExportRepository interface {
	// CreateHoursExport reads available credits, calls summarize, then persists
	// the snapshot and reserves those credits in the same transaction.
	CreateHoursExport(ctx context.Context, who Actor, scope HoursExportScope, proofBy string, summarize SummarizeCredits) (HoursExport, error)
	ListHoursExports(context.Context, Actor) ([]HoursExport, error)
	HoursExportDownload(context.Context, Actor, int32) (HoursExport, []HoursExportRow, error)
	ArchiveHoursExport(context.Context, Actor, int32) error
	RestoreHoursExport(context.Context, Actor, int32) error
}

// HoursExportScope selects a task or a half-open range of activity start times.
type HoursExportScope struct {
	TaskID     int32
	Start, End time.Time
	Month      string
}

// ExportCredit is an approved credit available to include in a new batch.
type ExportCredit struct {
	StudentNumber                                                                             string
	EnrollmentID, StudentID, TaskID, Minutes                                                  int32
	Name, Number, Project, Description, Location, Phone, StartsAt, CheckIn, CheckOut, ProofBy string
	Signature                                                                                 []byte
}

// SummarizeCredits converts the selected credits to workbook rows inside the reservation transaction.
type SummarizeCredits func([]ExportCredit) (HoursExport, []HoursExportRow, error)
