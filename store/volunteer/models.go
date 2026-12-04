// Package volunteer defines the database-independent school data contract.
package volunteer

import "errors"

// ManagedAccount is the school administrator's account directory entry.
type ManagedAccount struct {
	Owner     bool   `json:"owner"`
	CanDemote bool   `json:"canDemote"`
	ID        int32  `json:"id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	Role      string `json:"role"`
}

// Identity lists the roles granted to the authenticated account.
type Identity struct {
	ID    int32    `json:"id"`
	Roles []string `json:"roles"`
	Owner bool     `json:"owner"`
}

var (
	// ErrConflict indicates a duplicate or stale operation.
	ErrConflict = errors.New("记录状态已改变、账号已存在或名额已满")
	// ErrForbidden indicates that the actor cannot operate on the record.
	ErrForbidden = errors.New("你没有权限执行此操作")
	// ErrInvalid indicates that the supplied values cannot be applied.
	ErrInvalid = errors.New("请检查输入内容")
)

// InvalidInput carries a user-facing validation error.
type InvalidInput string

func (e InvalidInput) Error() string { return string(e) }
func (InvalidInput) Unwrap() error   { return ErrInvalid }

// HoursExport is a dated export batch and its import confirmation state.
type HoursExport struct {
	ID, RecordCount, StudentCount, HourTenths                           int32
	StartDate, EndDate, ProofBy, EnteredBy, CreatedAt, State, ChangedAt string
	TaskID                                                              int32
	TaskTitle, Month, InvalidatedAt                                     string
}

// HoursExportRow is one frozen approved activity record.
type HoursExportRow struct {
	Minutes                                                        int32
	Number, Name, Project, ServiceDate, CheckIn, CheckOut, ProofBy string
	TaskID, StudentID                                              int32
	Description, Location, Phone, StartsAt, CheckInAt, CheckOutAt  string
	HourTenths                                                     int32
	Signature                                                      []byte
}

// ActivityDate is the published activity shown on the school calendar.
type ActivityDate struct {
	ID       int32  `json:"id"`
	Title    string `json:"title"`
	StartsAt string `json:"startsAt"`
}

// AttendanceEntry is an enrollment on the task's downloadable roster.
type AttendanceEntry struct {
	Number, Name    string
	ApprovedMinutes int32
}

// MonthlyAttendanceEntry is an approved record for a monthly sign-in sheet.
type MonthlyAttendanceEntry struct {
	TaskID, StudentID                                                              int32
	Title, Description, Location, StartsAt, Number, Name, Phone, CheckIn, CheckOut string
	Minutes                                                                        int32
	Signature                                                                      []byte
}

// DirectHoursEntry is one student's award in a staff-entered batch.
type DirectHoursEntry struct {
	StudentID, Minutes, Revision              int32
	Choice, ExpectedStatus, CheckIn, CheckOut string
}

// DirectHoursBatch groups staff-entered awards by activity.
type DirectHoursBatch struct {
	Partial                      bool
	TaskID                       int32
	Title, Description, StartsAt string
	EstimatedMinutes             int32
	Entries                      []DirectHoursEntry
}

// DirectHoursResult reports independently committed student entries.
type DirectHoursResult struct {
	TaskID   int32            `json:"taskId"`
	Imported []int32          `json:"imported"`
	Failed   map[int32]string `json:"failed"`
}

// TeacherProfile holds the teacher's optional personal details.
type TeacherProfile struct {
	Faculty, Department, Position string
}

// HourRecord contains read-only reporting information without proof details.
type HourRecord struct {
	EnrollmentID, TaskID, StudentID, TeacherID, EstimatedMinutes, ApprovedMinutes int32
	TaskTitle, StudentName, ClassName, TeacherName, StartsAt, Status, ApprovedAt  string
	ExportState, StudentUsername, VolunteerNumber                                 string
	CheckIn, CheckOut                                                             string
	ReviewRevision                                                                int32
	CanRevokeReview                                                               bool
}

// ReviewerCandidate identifies a student eligible to review a task.
type ReviewerCandidate struct {
	ID                        int32
	Username, Name, ClassName string
}

// Actor identifies an authenticated user and their effective school role.
type Actor struct {
	ID   int32
	Name string
	Role string
}

// Registration contains a pending account request, with a pre-hashed password.
type Registration struct {
	ID                                                      int32
	Username, Name, ClassName, Hash, VolunteerNumber, Phone string
}

// Task is a published activity with its enrollment period and capacity.
type Task struct {
	Coordinates                                                   *TaskCoordinates
	Attachments                                                   []TaskAttachment
	ReviewerStudentID                                             int32
	ReviewerName                                                  string
	ID, Capacity, EstimatedMinutes, Claimed                       int32
	Title, Description, Location, StartsAt, Deadline, TeacherName string
	CanClaim, Hidden, CanEdit                                     bool
}

// Enrollment is the student's progress and any approved hours.
type Enrollment struct {
	ID, TaskID, EstimatedMinutes, AwardedMinutes    int32
	Title, StudentName, Status, Description, Reason string
	ProofIDs                                        []string
	ReviewRevision                                  int32
	CanRevokeReview                                 bool
	NeedsSignature                                  bool
}

// Proof holds the stable key and metadata of a disk-backed image.
type Proof struct {
	ID, MIME string
	Size     int
}

// TaskCoordinates points to a location explicitly selected for the task.
type TaskCoordinates struct {
	Latitude, Longitude float64
}

// TaskAttachment describes a task's managed photo or audio file.
type TaskAttachment struct {
	ID, Name, MIME string
	Size           int
}
