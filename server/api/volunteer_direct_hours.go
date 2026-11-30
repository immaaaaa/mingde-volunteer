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
