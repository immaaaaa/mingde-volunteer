// Package volunteer defines the database-independent school data contract.
package volunteer

import "errors"

// ManagedAccount is the school administrator's account directory entry.
type ManagedAccount struct {
	ID       int32  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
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
func (e InvalidInput) Unwrap() error { return ErrInvalid }

// HoursExport is a dated export batch and its import confirmation state.
type HoursExport struct {
	ID, RecordCount, StudentCount, HourTenths                           int32
	StartDate, EndDate, ProofBy, EnteredBy, CreatedAt, State, ChangedAt string
	TaskID                                                              int32
	TaskTitle, Month, InvalidatedAt                                     string
}

// HoursExportRow is the frozen interval total for one student.
type HoursExportRow struct {
	Number, Name, Project, ServiceDate string
	HourTenths                         int32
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

// TeacherProfile holds the teacher's optional personal details.
type TeacherProfile struct {
	Faculty, Department, Position string
}

// HourRecord contains read-only reporting information without proof details.
type HourRecord struct {
	EnrollmentID, TaskID, StudentID, TeacherID, EstimatedMinutes, ApprovedMinutes int32
	TaskTitle, StudentName, ClassName, TeacherName, StartsAt, Status, ApprovedAt  string
	ExportState, StudentUsername, VolunteerNumber                                 string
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
	ID                                               int32
	Username, Name, ClassName, Hash, VolunteerNumber string
}

// Task is a published activity with its enrollment period and capacity.
type Task struct {
	Coordinates                                                   *TaskCoordinates
	Attachments                                                   []TaskAttachment
	ReviewerStudentID                                             int32
	ReviewerName                                                  string
	ID, Capacity, EstimatedMinutes, Claimed                       int32
	Title, Description, Location, StartsAt, Deadline, TeacherName string
	CanClaim                                                      bool
}

// Enrollment is the student's progress and any approved hours.
type Enrollment struct {
	ID, TaskID, EstimatedMinutes, AwardedMinutes    int32
	Title, StudentName, Status, Description, Reason string
	ProofIDs                                        []string
	ReviewRevision                                  int32
	CanRevokeReview                                 bool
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
