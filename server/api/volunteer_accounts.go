package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) identity(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if r.Method == http.MethodPut {
		var input struct{ Role string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input); err != nil {
			httpFailure(w, school.ErrInvalid)
			return
		}
		if err := s.store.SwitchRole(r.Context(), actor, input.Role); err != nil {
			httpFailure(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	result, err := s.store.Identity(r.Context(), actor)
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *volunteerService) changeRole(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	var input struct{ Role string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.ChangeRole(r.Context(), actor, int32(id), input.Role); err != nil {
		httpFailure(w, err)
		return
	}
	s.api.Store.InvalidateUser(r.Context(), int32(id))
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) managedAccounts(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	accounts, err := s.store.ManagedAccounts(r.Context(), actor)
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(accounts)
}

func (s *volunteerService) manageAccount(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err = s.store.ManageAccount(r.Context(), actor, int32(id), r.Method == http.MethodPut); err != nil {
		httpFailure(w, err)
		return
	}
	s.api.Store.InvalidateUser(r.Context(), int32(id))
	w.WriteHeader(http.StatusNoContent)
}
