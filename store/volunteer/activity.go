package volunteer

// ActivityInfo is the activity information shown on details and invitation pages.
type ActivityInfo struct {
	ID                 int32          `json:"id"`
	Title              string         `json:"title"`
	Description        string         `json:"description"`
	Location           string         `json:"location"`
	StartsAt           string         `json:"startsAt"`
	Deadline           string         `json:"deadline"`
	TeacherName        string         `json:"teacherName"`
	EstimatedMinutes   int32          `json:"estimatedMinutes"`
	AllowRepeat        bool           `json:"allowRepeat"`
	ParticipationStart string         `json:"participationStart"`
	ParticipationEnd   string         `json:"participationEnd"`
	PositionsEnabled   bool           `json:"positionsEnabled"`
	Positions          []TaskPosition `json:"positions"`
}

// ParticipantIdentity is an existing identity that a reviewer must explicitly confirm.
type ParticipantIdentity struct {
	ID              int32  `json:"id"`
	Name            string `json:"name"`
	StudentNumber   string `json:"studentNumber"`
	VolunteerNumber string `json:"volunteerNumber"`
}

// ActivityParticipant represents one occurrence, including unapproved external submissions.
type ActivityParticipant struct {
	ID                int32                `json:"id"`
	Kind              string               `json:"kind"`
	StudentID         int32                `json:"studentId"`
	Name              string               `json:"name"`
	StudentNumber     string               `json:"studentNumber"`
	VolunteerNumber   string               `json:"volunteerNumber"`
	Phone             string               `json:"phone"`
	CheckIn           string               `json:"checkIn"`
	CheckOut          string               `json:"checkOut"`
	Minutes           int32                `json:"minutes"`
	Status            string               `json:"status"`
	Position          string               `json:"position"`
	HasSignature      bool                 `json:"hasSignature"`
	SignatureRequired bool                 `json:"signatureRequired"`
	CanReview         bool                 `json:"canReview"`
	CanEdit           bool                 `json:"canEdit"`
	Match             *ParticipantIdentity `json:"match,omitempty"`
	IdentityConflict  bool                 `json:"identityConflict"`
}

// ActivityInvitation describes a managed invitation without exposing its secret token.
type ActivityInvitation struct {
	ID        int32  `json:"id"`
	ExpiresAt string `json:"expiresAt"`
}

// ActivityDetail is a permission-filtered activity and its participation records.
type ActivityDetail struct {
	Activity      ActivityInfo          `json:"activity"`
	Records       []ActivityParticipant `json:"records"`
	CanViewRoster bool                  `json:"canViewRoster"`
	CanAdd        bool                  `json:"canAdd"`
	CanInvite     bool                  `json:"canInvite"`
	Invitation    *ActivityInvitation   `json:"invitation,omitempty"`
}

// InvitationForm contains only the public activity and the form expiration time.
type InvitationForm struct {
	Activity  ActivityInfo `json:"activity"`
	ExpiresAt string       `json:"expiresAt"`
}

// InvitationSubmission is the information a participant submits without a login account.
type InvitationSubmission struct {
	PositionID      int32  `json:"positionId"`
	Name            string `json:"name"`
	StudentNumber   string `json:"studentNumber"`
	VolunteerNumber string `json:"volunteerNumber"`
	Phone           string `json:"phone"`
	CheckIn         string `json:"checkIn"`
	CheckOut        string `json:"checkOut"`
	Minutes         int32  `json:"minutes"`
	Signature       []byte `json:"signature"`
}

// InvitationReview confirms the recipient identity and the approved attendance interval.
type InvitationReview struct {
	Approve   bool   `json:"approve"`
	StudentID int32  `json:"studentId"`
	CheckIn   string `json:"checkIn"`
	CheckOut  string `json:"checkOut"`
	Minutes   int32  `json:"minutes"`
}

// ParticipantTimeEdit changes attendance without changing approval status.
type ParticipantTimeEdit struct {
	CheckIn          string `json:"checkIn"`
	CheckOut         string `json:"checkOut"`
	Minutes          int32  `json:"minutes"`
	ExpectedCheckIn  string `json:"expectedCheckIn"`
	ExpectedCheckOut string `json:"expectedCheckOut"`
	ExpectedMinutes  int32  `json:"expectedMinutes"`
	ExpectedStatus   string `json:"expectedStatus"`
}
