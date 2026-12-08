package api

import (
	"encoding/json"
	"net/http"
	"time"

	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) registrationWindow(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	window, err := s.store.RegistrationWindow(r.Context(), actor)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, window)
}

func (s *volunteerService) setRegistrationWindow(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Amount int64  `json:"amount"`
		Unit   string `json:"unit"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	var unit time.Duration
	switch input.Unit {
	case "minute":
		unit = time.Minute
	case "hour":
		unit = time.Hour
	case "day":
		unit = 24 * time.Hour
	case "week":
		unit = 7 * 24 * time.Hour
	default:
		httpFailure(w, school.ErrInvalid)
		return
	}
	if input.Amount < 1 || input.Amount > int64((1<<63-1)/unit) {
		httpFailure(w, school.ErrInvalid)
		return
	}
	s.changeRegistrationWindow(w, r, time.Duration(input.Amount)*unit)
}

func (s *volunteerService) cancelRegistrationWindow(w http.ResponseWriter, r *http.Request) {
	s.changeRegistrationWindow(w, r, 0)
}

func (s *volunteerService) changeRegistrationWindow(w http.ResponseWriter, r *http.Request, duration time.Duration) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if err := s.store.SetRegistrationWindow(r.Context(), actor, duration); err != nil {
		httpFailure(w, err)
		return
	}
	s.registrationWindow(w, r)
}
