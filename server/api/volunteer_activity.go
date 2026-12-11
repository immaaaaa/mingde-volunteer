package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/usememos/memos/internal/clientip"
	"github.com/usememos/memos/internal/ratelimit"
	school "github.com/usememos/memos/store/volunteer"
)

func activityID(r *http.Request, name string) (int32, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 32)
	if err != nil || id < 1 {
		return 0, school.ErrInvalid
	}
	return int32(id), nil
}

func (s *volunteerService) pendingActivityInvitations(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	result, err := s.store.PendingActivityInvitations(r.Context(), who)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, result)
}

func (s *volunteerService) activityDetail(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	detail, err := s.store.ActivityDetail(r.Context(), who, id)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, detail)
}

func invitationHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *volunteerService) createActivityInvitation(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	var input struct {
		ExpiresAt string `json:"expiresAt"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	deadline, err := time.Parse(time.RFC3339, input.ExpiresAt)
	if err != nil {
		httpFailure(w, school.InvalidInput("请选择有效的链接截止时间"))
		return
	}
	token := rand.Text()
	invitation, err := s.store.CreateActivityInvitation(r.Context(), who, id, invitationHash(token), deadline)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, map[string]any{"invitation": invitation, "path": "/join/" + token})
}

func (s *volunteerService) closeActivityInvitation(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	if err := s.store.CloseActivityInvitation(r.Context(), who, id); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) publicInvitation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	token := r.PathValue("token")
	if len(token) < 26 || len(token) > 128 {
		httpFailure(w, school.InvalidInput("填写链接已失效或关闭，请联系活动老师"))
		return
	}
	if s.api.RateLimiter != nil {
		peer := clientip.FromContext(r.Context())
		if peer == "" {
			peer, _, _ = net.SplitHostPort(r.RemoteAddr)
		}
		decision := s.api.RateLimiter.Consume(ratelimit.ScopeAnonymous, "activity-invitation:"+peer, 1)
		if !decision.Allowed {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(decision.RetryAfter.Seconds()))))
			http.Error(w, "提交较频繁，请稍后再试", http.StatusTooManyRequests)
			return
		}
	}
	hash := invitationHash(token)
	if r.Method == http.MethodGet {
		form, err := s.store.InvitationForm(r.Context(), hash)
		if err != nil {
			httpFailure(w, err)
			return
		}
		writeVolunteerJSON(w, form)
		return
	}
	var input school.InvitationSubmission
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := validateSignature(input.Signature); err != nil {
		httpFailure(w, err)
		return
	}
	id, err := s.store.SubmitInvitation(r.Context(), hash, input)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, map[string]any{"id": id, "status": "pending"})
}

func (s *volunteerService) reviewInvitation(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	taskID, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "submission")
	if err != nil {
		httpFailure(w, err)
		return
	}
	var input school.InvitationReview
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.ReviewInvitation(r.Context(), who, taskID, id, input); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) participantSignature(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	taskID, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "participant")
	if err != nil {
		httpFailure(w, err)
		return
	}
	content, err := s.store.ParticipantSignature(r.Context(), who, taskID, r.PathValue("kind"), id)
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(content)
}

func (s *volunteerService) editParticipantTimes(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	taskID, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "participant")
	if err != nil {
		httpFailure(w, err)
		return
	}
	var input school.ParticipantTimeEdit
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.EditParticipantTimes(r.Context(), who, taskID, r.PathValue("kind"), id, input); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) deleteParticipant(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	taskID, err := activityID(r, "id")
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := activityID(r, "participant")
	if err != nil {
		httpFailure(w, err)
		return
	}
	proofs, err := s.store.DeleteParticipant(r.Context(), who, taskID, r.PathValue("kind"), id)
	if err != nil {
		httpFailure(w, err)
		return
	}
	for _, proof := range proofs {
		removeFile(filepath.Join(s.proofDir, proof))
	}
	w.WriteHeader(http.StatusNoContent)
}
