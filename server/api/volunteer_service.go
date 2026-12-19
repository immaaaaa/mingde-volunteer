package api

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"connectrpc.com/connect"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/protobuf/types/known/emptypb"

	coreuser "github.com/usememos/memos/core/user"
	"github.com/usememos/memos/core/volunteerbackup"
	pb "github.com/usememos/memos/proto/gen/api"
	"github.com/usememos/memos/proto/gen/api/apiconnect"
	"github.com/usememos/memos/server/auth"
	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

type volunteerService struct {
	dataMu      sync.RWMutex
	backupOp    sync.Mutex
	maintenance atomic.Bool
	backups     *volunteerbackup.Manager
	refreshAuth func() error
	updateMu    sync.Mutex
	api         *APIService
	store       school.Repository
	proofDir    string
	taskFileDir string
}

const (
	schoolPasswordMinBytes = 8
	schoolPasswordMaxBytes = 72
)

// NewVolunteerHandler exposes school routes and only the upstream calls needed for sign-in and local setup.
func (s *APIService) NewVolunteerHandler(ctx context.Context, db school.Repository) (http.Handler, error) {
	backups, err := volunteerbackup.Open(s.Store.GetDataDir(), s.Profile.Version, db)
	if err != nil {
		return nil, err
	}
	recovered, err := backups.Recover(ctx)
	if err != nil {
		return nil, err
	}
	if recovered {
		s.Store.InvalidateCaches(ctx)
		basic, err := s.Store.GetInstanceBasicSetting(ctx)
		if err != nil {
			return nil, err
		}
		if basic.SecretKey != "" {
			s.Secret = basic.SecretKey
		}
	}
	files, err := openManagedDirectory(ctx, filepath.Join(s.Store.GetDataDir(), "proofs"), db.HasProof)
	if err != nil {
		return nil, err
	}
	taskFiles, err := openManagedDirectory(ctx, filepath.Join(s.Store.GetDataDir(), "task-files"), db.HasTaskAttachment)
	if err != nil {
		return nil, err
	}
	service := &volunteerService{api: s, store: db, proofDir: files, taskFileDir: taskFiles, backups: backups}
	s.volunteer = service
	upstream, err := s.NewHandler(ctx)
	if err != nil {
		return nil, err
	}
	authorizer := NewAuthorizer(s.Store, s.Secret).WithRateLimiter(s.RateLimiter)
	rpcPath, rpc := apiconnect.NewVolunteerServiceHandler(service,
		connect.WithInterceptors(NewMetadataInterceptor(), NewRecoveryInterceptor(false), NewAuthInterceptor(authorizer)),
		connect.WithReadMaxBytes(64<<10))
	mux := http.NewServeMux()
	service.refreshAuth = func() error {
		nextUpstream, err := s.NewHandler(ctx)
		if err != nil {
			return err
		}
		nextAuthorizer := NewAuthorizer(s.Store, s.Secret).WithRateLimiter(s.RateLimiter)
		_, nextRPC := apiconnect.NewVolunteerServiceHandler(service, connect.WithInterceptors(NewMetadataInterceptor(), NewRecoveryInterceptor(false), NewAuthInterceptor(nextAuthorizer)), connect.WithReadMaxBytes(64<<10))
		upstream, rpc = nextUpstream, nextRPC
		return nil
	}
	mux.Handle(rpcPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { rpc.ServeHTTP(w, r) }))
	mux.HandleFunc("GET /api/volunteer/todos", service.todos)
	mux.HandleFunc("GET /api/volunteer/activities/{id}", service.activityDetail)
	mux.HandleFunc("PUT /api/volunteer/activities/{id}/participants/{kind}/{participant}/times", service.editParticipantTimes)
	mux.HandleFunc("DELETE /api/volunteer/activities/{id}/participants/{kind}/{participant}", service.deleteParticipant)
	mux.HandleFunc("GET /api/volunteer/activities/pending-invitations", service.pendingActivityInvitations)
	mux.HandleFunc("POST /api/volunteer/activities/{id}/invitation", service.createActivityInvitation)
	mux.HandleFunc("DELETE /api/volunteer/activities/{id}/invitation", service.closeActivityInvitation)
	mux.HandleFunc("POST /api/volunteer/activities/{id}/submissions/{submission}/review", service.reviewInvitation)
	mux.HandleFunc("GET /api/volunteer/activities/{id}/signatures/{kind}/{participant}", service.participantSignature)
	for _, route := range publicVolunteerInvitationRoutes {
		mux.HandleFunc(route, service.publicInvitation)
	}
	mux.HandleFunc("GET /api/volunteer/registration-window", service.registrationWindow)
	mux.HandleFunc("PUT /api/volunteer/registration-window", service.setRegistrationWindow)
	mux.HandleFunc("DELETE /api/volunteer/registration-window", service.cancelRegistrationWindow)
	mux.HandleFunc("POST /api/volunteer/todos/read", service.readTodos)
	mux.HandleFunc("GET /api/volunteer/backups", service.listBackups)
	mux.HandleFunc("POST /api/volunteer/backups", service.createBackup)
	mux.HandleFunc("PUT /api/volunteer/backups/settings", service.backupSettings)
	mux.HandleFunc("POST /api/volunteer/backups/history", service.importHistory)
	mux.HandleFunc("POST /api/volunteer/backups/import", service.importBackup)
	mux.HandleFunc("GET /api/volunteer/backups/{id}/preview", service.previewBackup)
	mux.HandleFunc("GET /api/volunteer/backups/{id}/download", service.downloadBackup)
	mux.HandleFunc("DELETE /api/volunteer/backups/{id}", service.deleteBackup)
	mux.HandleFunc("POST /api/volunteer/backups/restore", service.restoreBackup)
	mux.HandleFunc("POST /api/volunteer/tasks", service.saveTask)
	mux.HandleFunc("PUT /api/volunteer/tasks/{id}", service.saveTask)
	mux.HandleFunc("DELETE /api/volunteer/tasks/{id}", service.deleteTask)
	mux.HandleFunc("PUT /api/volunteer/tasks/{id}/visibility", service.setTaskVisibility)
	mux.HandleFunc("GET /api/volunteer/tasks/{id}/attendance.xlsx", service.downloadAttendance)
	mux.HandleFunc("GET /api/volunteer/monthly-attendance", service.monthlyAttendance)
	mux.HandleFunc("GET /api/volunteer/activity-dates", service.activityDates)
	mux.HandleFunc("GET /api/volunteer/accounts", service.managedAccounts)
	mux.HandleFunc("POST /api/volunteer/accounts/{id}/reset-password", service.resetAccountPassword)
	mux.HandleFunc("POST /api/volunteer/request-hours", service.requestHours)
	mux.HandleFunc("GET /api/volunteer/update", service.updateAvailability)
	mux.HandleFunc("POST /api/volunteer/update", service.installUpdate)
	mux.HandleFunc("GET /api/volunteer/identity", service.identity)
	mux.HandleFunc("PUT /api/volunteer/identity", service.identity)
	mux.HandleFunc("PUT /api/volunteer/accounts/{id}/role", service.changeRole)
	mux.HandleFunc("DELETE /api/volunteer/accounts/{id}", service.manageAccount)
	mux.HandleFunc("PUT /api/volunteer/accounts/{id}/administrator", service.manageAccount)
	mux.HandleFunc("GET /api/volunteer/task-files/{id}", service.readTaskAttachment)
	mux.HandleFunc("POST /api/volunteer/enrollments/{id}/submission", service.submit)
	mux.HandleFunc("DELETE /api/volunteer/enrollments/{id}", service.cancelClaim)
	mux.HandleFunc("PUT /api/volunteer/enrollments/{id}/attendance", service.setAttendance)
	mux.HandleFunc("GET /api/volunteer/enrollments/{id}/attendance", service.setAttendance)
	mux.HandleFunc("PUT /api/volunteer/attendance", service.setAttendanceBatch)
	mux.HandleFunc("PUT /api/volunteer/enrollments/{id}/hours", service.adjustHours)
	mux.HandleFunc("POST /api/volunteer/direct-hours", service.enterHours)
	mux.HandleFunc("POST /api/volunteer/enrollments/{id}/review", service.reviewWithTimes)
	mux.HandleFunc("POST /api/volunteer/enrollments/{id}/signature", service.signEnrollment)
	mux.HandleFunc("GET /api/volunteer/proofs/{id}", service.readProof)
	mux.HandleFunc("GET /api/volunteer/images/{kind}", service.readImage)
	mux.HandleFunc("GET /api/volunteer/hours-exports/{id}", service.downloadHoursExport)
	mux.HandleFunc("GET /api/volunteer/hours-exports/{id}/package", service.downloadHoursPackage)
	var bootstrap sync.Mutex
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/memos.api.AuthService/SignIn", "/memos.api.AuthService/SignOut",
			"/memos.api.AuthService/RefreshToken", "/memos.api.AuthService/GetCurrentUser",
			"/memos.api.InstanceService/GetInstanceProfile", "/memos.api.InstanceService/BatchGetInstanceSettings",
			"/memos.api.UserService/ListUserSettings":
			upstream.ServeHTTP(w, r)
		case "/memos.api.UserService/CreateUser":
			peer, _, _ := net.SplitHostPort(r.RemoteAddr)
			ip := net.ParseIP(peer)
			host := strings.ToLower(r.Host)
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			// Bootstrap only from a local browser and only while the account table is empty.
			if ip == nil || !ip.IsLoopback() || (host != "localhost" && host != "127.0.0.1" && host != "::1" && host != "[::1]") {
				http.NotFound(w, r)
				return
			}
			bootstrap.Lock()
			defer bootstrap.Unlock()
			limit := 1
			users, err := s.Store.ListUsers(r.Context(), &store.FindUser{Limit: &limit})
			if err != nil || len(users) != 0 {
				http.NotFound(w, r)
				return
			}
			upstream.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setAPIResponseNoStoreHeaders(w.Header())
		if service.maintenance.Load() {
			w.Header().Set("Retry-After", "5")
			http.Error(w, "系统正在恢复数据，请稍后重新登录。", http.StatusServiceUnavailable)
			return
		}
		control := strings.HasPrefix(r.URL.Path, "/api/volunteer/backups") || (r.URL.Path == "/api/volunteer/update" && r.Method == http.MethodPost)
		if !control {
			service.dataMu.RLock()
			defer service.dataMu.RUnlock()
			if service.maintenance.Load() {
				http.Error(w, "系统正在恢复数据，请稍后重新登录。", http.StatusServiceUnavailable)
				return
			}
		}
		mux.ServeHTTP(w, r)
	}), nil
}

func (s *volunteerService) actor(ctx context.Context) (school.Actor, error) {
	account, err := s.api.fetchCurrentUser(ctx)
	if err != nil {
		return school.Actor{}, serviceError(err)
	}
	if account == nil {
		return school.Actor{}, connect.NewError(connect.CodeUnauthenticated, errors.New("请先登录"))
	}
	a, err := s.store.Actor(ctx, schoolAccount(account))
	return a, serviceError(err)
}

func schoolAccount(user *store.User) school.Account {
	return school.Account{ID: user.ID, Username: user.Username, DisplayName: user.Nickname, Admin: user.Role == store.RoleAdmin}
}

func registrationInput(req *pb.VolunteerRegistrationInput, student bool) (school.Registration, error) {
	application := school.Registration{
		Username: strings.TrimSpace(req.GetUsername()), Name: strings.TrimSpace(req.GetName()), ClassName: strings.TrimSpace(req.GetClassName()),
	}
	password := req.GetPassword()
	if student {
		password = application.Username
		application.VolunteerNumber = req.GetVolunteerNumber()
		application.Phone = req.GetPhone()
	}
	if coreuser.ValidateUsername(application.Username) != nil || (!student && len(password) < schoolPasswordMinBytes) || len(password) > schoolPasswordMaxBytes ||
		application.Name == "" || utf8.RuneCountInString(application.Name) > 40 ||
		utf8.RuneCountInString(application.ClassName) > 40 {
		return application, school.ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	application.Hash = string(hash)
	return application, err
}

func serviceError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, school.ErrInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, school.ErrConflict):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, school.ErrForbidden):
		return connect.NewError(connect.CodePermissionDenied, err)
	default:
		slog.Error("volunteer operation failed", "error", err)
		return connect.NewError(connect.CodeInternal, errors.New("服务暂时无法完成操作"))
	}
}

func emptyResponse(err error) (*connect.Response[emptypb.Empty], error) {
	if err != nil {
		return nil, serviceError(err)
	}
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (s *volunteerService) SubmitRegistration(ctx context.Context, req *connect.Request[pb.VolunteerRegistrationInput]) (*connect.Response[emptypb.Empty], error) {
	r, err := registrationInput(req.Msg, true)
	if err != nil {
		return emptyResponse(err)
	}
	automatic, err := s.store.RegisterStudent(ctx, r)
	response, err := emptyResponse(err)
	if err != nil {
		return nil, err
	}
	if automatic {
		response.Header().Set("X-Volunteer-Registration-Approved", "true")
	}
	return response, nil
}

func (s *volunteerService) CreateTeacher(ctx context.Context, req *connect.Request[pb.VolunteerRegistrationInput]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	if a.Role != "admin" {
		return emptyResponse(school.ErrForbidden)
	}
	r, err := registrationInput(req.Msg, false)
	if err != nil {
		return emptyResponse(err)
	}
	return emptyResponse(s.store.CreateTeacher(ctx, a, r))
}

func (s *volunteerService) ReviewRegistration(ctx context.Context, req *connect.Request[pb.VolunteerReviewRegistrationRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.ReviewRegistration(ctx, a, req.Msg.GetRegistrationId(), req.Msg.GetApprove(), req.Msg.GetLegacyVolunteerNumber()))
}

func (s *volunteerService) BindVolunteerNumber(ctx context.Context, req *connect.Request[pb.VolunteerBindNumberRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.BindVolunteerNumber(ctx, a, req.Msg.GetVolunteerNumber()))
}

func (s *volunteerService) SetStudentPhone(ctx context.Context, req *connect.Request[pb.VolunteerPhoneRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.SetStudentPhone(ctx, a, req.Msg.GetPhone()))
}

func (s *volunteerService) PublishTask(ctx context.Context, req *connect.Request[pb.VolunteerPublishTaskRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	_, err = s.store.SaveTask(ctx, a, taskFromMessage(req.Msg), nil, nil)
	return emptyResponse(err)
}

func (s *volunteerService) ListReviewerCandidates(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[pb.VolunteerReviewerCandidates], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	students, err := s.store.ReviewerCandidates(ctx, a)
	if err != nil {
		return nil, serviceError(err)
	}
	result := &pb.VolunteerReviewerCandidates{}
	for _, student := range students {
		result.Students = append(result.Students, &pb.VolunteerReviewerCandidate{
			StudentId: student.ID, Username: student.Username, Name: student.Name, ClassName: student.ClassName,
		})
	}
	return connect.NewResponse(result), nil
}

func (s *volunteerService) ClaimTask(ctx context.Context, req *connect.Request[pb.VolunteerClaimTaskRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	signature := req.Msg.GetSignaturePng()
	if err := validateSignature(signature); err != nil {
		return emptyResponse(err)
	}
	if positionID := req.Msg.GetPositionId(); positionID != 0 {
		return emptyResponse(s.store.ClaimPosition(ctx, a, req.Msg.GetTaskId(), positionID, signature))
	}
	return emptyResponse(s.store.Claim(ctx, a, req.Msg.GetTaskId(), signature, req.Msg.GetCheckIn(), req.Msg.GetCheckOut()))
}

func validateSignature(signature []byte) error {
	if len(signature) == 0 || len(signature) > 40<<10 {
		return school.InvalidInput("请填写签名")
	}
	config, err := png.DecodeConfig(bytes.NewReader(signature))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 1200 || config.Height > 600 {
		return school.InvalidInput("请重新填写签名")
	}
	img, err := png.Decode(bytes.NewReader(signature))
	if err != nil {
		return school.InvalidInput("请重新填写签名")
	}
	hasInk := false
	for y := 0; y < config.Height && !hasInk; y++ {
		for x := 0; x < config.Width; x++ {
			_, _, _, alpha := img.At(x, y).RGBA()
			if alpha != 0 {
				hasInk = true
				break
			}
		}
	}
	if !hasInk {
		return school.InvalidInput("请填写签名")
	}
	return nil
}

func (s *volunteerService) ReviewCompletion(ctx context.Context, req *connect.Request[pb.VolunteerReviewCompletionRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	r := req.Msg
	return emptyResponse(s.store.Review(ctx, a, r.GetEnrollmentId(), r.GetApprove(), r.GetMinutes(), r.GetReason()))
}

func (s *volunteerService) RevokeCompletionReview(ctx context.Context, req *connect.Request[pb.VolunteerRevokeCompletionReviewRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.RevokeReview(ctx, a, req.Msg.GetEnrollmentId(), req.Msg.GetReviewRevision()))
}

func (s *volunteerService) GetDashboard(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[pb.VolunteerDashboard], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	tasks, err := s.store.Tasks(ctx, a)
	if err != nil {
		return nil, serviceError(err)
	}
	enrollments, err := s.store.Enrollments(ctx, a, false)
	if err != nil {
		return nil, serviceError(err)
	}
	result := &pb.VolunteerDashboard{Name: a.Name, Role: a.Role}
	{
		result.VolunteerNumber, err = s.store.VolunteerNumber(ctx, a)
		if err != nil {
			return nil, serviceError(err)
		}
	}
	if a.Role == "student" {
		result.Phone, err = s.store.StudentPhone(ctx, a)
		if err != nil {
			return nil, serviceError(err)
		}
	}
	if a.Role == "teacher" {
		profile, err := s.store.TeacherProfile(ctx, a)
		if err != nil {
			return nil, serviceError(err)
		}
		result.TeacherProfile = &pb.VolunteerTeacherProfile{
			Faculty: profile.Faculty, Department: profile.Department, Position: profile.Position,
		}
	}
	for _, t := range tasks {
		task := &pb.VolunteerTask{Id: t.ID, Title: t.Title, Description: t.Description, Location: t.Location, StartsAt: t.StartsAt,
			Deadline: t.Deadline, Capacity: t.Capacity, EstimatedMinutes: t.EstimatedMinutes, Claimed: t.Claimed, TeacherName: t.TeacherName, CanClaim: t.CanClaim, Hidden: t.Hidden, CanEdit: t.CanEdit, AllowRepeat: t.AllowRepeat, ParticipationStart: t.ParticipationStart, ParticipationEnd: t.ParticipationEnd,
			PositionsEnabled: t.PositionsEnabled}
		for _, position := range t.Positions {
			task.Positions = append(task.Positions, &pb.VolunteerTaskPosition{Id: position.ID, Name: position.Name, StartsAt: position.StartsAt,
				EndsAt: position.EndsAt, Minutes: position.Minutes, Capacity: position.Capacity, Claimed: position.Claimed, ClaimedByMe: position.ClaimedByMe})
		}
		if a.Role != "student" || t.ReviewerStudentID == a.ID {
			task.ReviewerName = t.ReviewerName
			task.ReviewerStudentId = t.ReviewerStudentID
		}
		if p := t.Coordinates; p != nil {
			task.Coordinates = &pb.VolunteerTaskCoordinates{Latitude: p.Latitude, Longitude: p.Longitude}
		}
		for _, file := range t.Attachments {
			task.Attachments = append(task.Attachments, &pb.VolunteerTaskAttachment{Id: file.ID, Name: file.Name, Mime: file.MIME, Size: int32(file.Size)})
		}
		if a.Role == "student" && t.ReviewerStudentID == a.ID {
			result.CanReviewDelegatedTasks = true
		}
		result.Tasks = append(result.Tasks, task)
	}
	if a.Role == "student" {
		delegated, err := s.store.Enrollments(ctx, a, true)
		if err != nil {
			return nil, serviceError(err)
		}
		result.CanReviewDelegatedTasks = result.CanReviewDelegatedTasks || len(delegated) > 0
		for _, e := range delegated {
			result.DelegatedReviews = append(result.DelegatedReviews, enrollmentMessage(e))
		}
	}
	for _, e := range enrollments {
		if a.Role == "student" {
			result.TotalMinutes += e.AwardedMinutes
		}
		result.Enrollments = append(result.Enrollments, enrollmentMessage(e))
	}
	if a.Role == "admin" || a.Role == "teacher" {
		applications, err := s.store.Registrations(ctx, a)
		if err != nil {
			return nil, serviceError(err)
		}
		for _, r := range applications {
			result.Registrations = append(result.Registrations, &pb.VolunteerRegistration{
				Id: r.ID, Username: r.Username, Name: r.Name, ClassName: r.ClassName, VolunteerNumber: r.VolunteerNumber,
			})
		}
	}
	return connect.NewResponse(result), nil
}

func enrollmentMessage(e school.Enrollment) *pb.VolunteerEnrollment {
	return &pb.VolunteerEnrollment{Id: e.ID, TaskId: e.TaskID, Title: e.Title, StudentName: e.StudentName,
		Status: e.Status, Description: e.Description, EstimatedMinutes: e.EstimatedMinutes, AwardedMinutes: e.AwardedMinutes, Reason: e.Reason, ProofIds: e.ProofIDs,
		ReviewRevision: e.ReviewRevision, CanRevokeReview: e.CanRevokeReview, CheckIn: e.CheckIn, CheckOut: e.CheckOut, NeedsSignature: e.NeedsSignature,
		Position: e.Position}
}

func (s *volunteerService) httpActor(r *http.Request) (school.Actor, error) {
	user, err := auth.NewAuthenticator(s.api.Store, s.api.Secret).AuthenticateToUser(r.Context(), r.Header.Get("Authorization"), "")
	if err != nil {
		return school.Actor{}, serviceError(err)
	}
	if user == nil {
		return school.Actor{}, connect.NewError(connect.CodeUnauthenticated, errors.New("请先登录"))
	}
	a, err := s.store.Actor(r.Context(), schoolAccount(user))
	return a, serviceError(err)
}
