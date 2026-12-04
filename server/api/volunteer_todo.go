package api

import (
	"encoding/json"
	"net/http"

	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) currentTodos(r *http.Request, who school.Actor) ([]school.Todo, error) {
	items, err := s.store.TodoItems(r.Context(), who)
	if err != nil {
		return nil, err
	}
	if who.Role == "admin" {
		_, status := s.backups.Configuration()
		if status.Error != "" {
			items = append(items, school.Todo{Key: "backup-failure", Version: status.FailedAt, Kind: "backup", Title: "备份或恢复操作失败", Detail: status.Error, Count: 1})
		}
	}
	read, err := s.store.TodoReadVersions(r.Context(), who)
	if err != nil {
		return nil, err
	}
	for i := range items {
		version, seen := read[items[i].Key]
		items[i].Unread = !seen || version != items[i].Version
	}
	return items, nil
}

func (s *volunteerService) todos(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	items, err := s.currentTodos(r, who)
	if err != nil {
		httpFailure(w, err)
		return
	}
	pending, unread := 0, 0
	for _, item := range items {
		pending += item.Count
		if item.Unread {
			unread++
		}
	}
	writeVolunteerJSON(w, map[string]any{"items": items, "pending": pending, "unread": unread})
}

func (s *volunteerService) readTodos(w http.ResponseWriter, r *http.Request) {
	who, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	var input struct {
		Items []school.TodoReceipt `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&input); err != nil || len(input.Items) > 500 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	items, err := s.currentTodos(r, who)
	if err != nil {
		httpFailure(w, err)
		return
	}
	active := map[string]string{}
	for _, item := range items {
		active[item.Key] = item.Version
	}
	receipts := []school.TodoReceipt{}
	for _, receipt := range input.Items {
		if version, ok := active[receipt.Key]; ok && receipt.Version == version {
			receipts = append(receipts, receipt)
		}
	}
	if err := s.store.MarkTodosRead(r.Context(), who, receipts); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeVolunteerJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}
