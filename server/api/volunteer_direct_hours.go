package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) enterHours(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	var batch school.DirectHoursBatch
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if batch.Partial {
		result, err := s.store.ImportHours(r.Context(), a, batch)
		if err != nil {
			httpFailure(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	if err := s.store.EnterHours(r.Context(), a, batch); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) signEnrollment(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 40<<10)
	signature, err := io.ReadAll(r.Body)
	if err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := validateSignature(signature); err != nil {
		httpFailure(w, err)
		return
	}
	if err := s.store.SignEnrollment(r.Context(), a, int32(id), signature); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) reviewWithTimes(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	var input struct {
		Approve                   bool
		Minutes                   int32
		Reason, CheckIn, CheckOut string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	var times []string
	if input.Approve {
		times = []string{input.CheckIn, input.CheckOut}
	}
	if err := s.store.Review(r.Context(), who, int32(id), input.Approve, input.Minutes, input.Reason, times...); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) requestHours(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	var batch school.DirectHoursBatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&batch); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.RequestHours(r.Context(), who, batch); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
