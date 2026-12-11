package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"

	// Register the GIF decoder used to inspect activity attachments.
	_ "image/gif"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	// Register the WebP decoder used to inspect activity attachments.
	_ "golang.org/x/image/webp"
	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/usememos/memos/proto/gen/api"
	school "github.com/usememos/memos/store/volunteer"
)

const taskFileLimit = 20 << 20

func taskFromMessage(t *pb.VolunteerPublishTaskRequest) school.Task {
	task := school.Task{Title: t.GetTitle(), Description: t.GetDescription(), Location: t.GetLocation(), StartsAt: t.GetStartsAt(),
		Deadline: t.GetDeadline(), Capacity: t.GetCapacity(), EstimatedMinutes: t.GetEstimatedMinutes(), ReviewerStudentID: t.GetReviewerStudentId(), AllowRepeat: t.GetAllowRepeat(), ParticipationStart: t.GetParticipationStart(), ParticipationEnd: t.GetParticipationEnd(),
		PositionsEnabled: t.GetPositionsEnabled()}
	for _, position := range t.GetPositions() {
		task.Positions = append(task.Positions, school.TaskPosition{ID: position.GetId(), Name: position.GetName(), StartsAt: position.GetStartsAt(),
			EndsAt: position.GetEndsAt(), Minutes: position.GetMinutes(), Capacity: position.GetCapacity(), Claimed: position.GetClaimed()})
	}
	if p := t.GetCoordinates(); p != nil {
		task.Coordinates = &school.TaskCoordinates{Latitude: p.GetLatitude(), Longitude: p.GetLongitude()}
	}
	return task
}

func taskMediaType(file io.ReadSeeker, name string) (string, error) {
	header := make([]byte, 4096)
	n, err := io.ReadFull(file, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	header = header[:n]
	switch kind := http.DetectContentType(header); kind {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return "", err
		}
		cfg, _, err := image.DecodeConfig(file)
		if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 40_000_000/cfg.Height {
			return kind, nil
		}
	case "audio/mpeg":
		return kind, nil
	case "audio/wave", "audio/wav":
		return "audio/wav", nil
	case "application/ogg", "audio/ogg":
		if bytes.Contains(header, []byte("OpusHead")) || bytes.Contains(header, []byte("vorbis")) {
			return "audio/ogg", nil
		}
	case "video/webm":
		if bytes.Contains(header, []byte("A_OPUS")) || bytes.Contains(header, []byte("A_VORBIS")) {
			return "audio/webm", nil
		}
	case "video/mp4", "application/octet-stream":
		if len(header) > 12 && strings.EqualFold(filepath.Ext(name), ".m4a") && string(header[4:8]) == "ftyp" {
			return "audio/mp4", nil
		}
		if len(header) > 4 && strings.EqualFold(filepath.Ext(name), ".mp3") && header[0] == 0xff && header[1]&0xe0 == 0xe0 && header[1]&0x06 != 0 {
			return "audio/mpeg", nil
		}
	default:
		return "", school.ErrInvalid
	}
	return "", school.ErrInvalid
}

func (s *volunteerService) saveTask(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if a.Role != "teacher" && a.Role != "admin" {
		httpFailure(w, school.ErrForbidden)
		return
	}
	var taskID int64
	if r.Method == http.MethodPut {
		taskID, err = strconv.ParseInt(r.PathValue("id"), 10, 32)
		if err != nil || taskID < 1 {
			httpFailure(w, school.ErrInvalid)
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5*taskFileLimit+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		http.Error(w, "请检查附件，可上传 5 个文件，每个最大 20 MB", http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	var request pb.VolunteerPublishTaskRequest
	if err := protojson.Unmarshal([]byte(r.FormValue("task")), &request); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	task := taskFromMessage(&request)
	task.ID = int32(taskID)
	keep := r.MultipartForm.Value["keep"]
	files := r.MultipartForm.File["attachment"]
	if len(keep)+len(files) > 5 {
		http.Error(w, "每项任务最多添加 5 个附件", http.StatusBadRequest)
		return
	}
	var added []school.TaskAttachment
	committed := false
	defer func() {
		if committed {
			return
		}
		for _, attachment := range added {
			exists, err := s.store.HasTaskAttachment(context.WithoutCancel(r.Context()), attachment.ID)
			if err == nil && !exists {
				removeFile(filepath.Join(s.taskFileDir, attachment.ID))
			}
		}
	}()
	for _, header := range files {
		name := path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
		if len(name) > 240 || header.Size < 1 || header.Size > taskFileLimit {
			http.Error(w, "附件文件名过长或超过 20 MB", http.StatusBadRequest)
			return
		}
		file, err := header.Open()
		if err != nil {
			httpFailure(w, err)
			return
		}
		metadata, err := saveManagedFile(s.taskFileDir, file, taskFileLimit, func(source io.ReadSeeker) (string, error) {
			return taskMediaType(source, name)
		})
		file.Close()
		if errors.Is(err, school.ErrInvalid) {
			http.Error(w, "请上传支持的图片或音频文件", http.StatusBadRequest)
			return
		}
		if err != nil {
			httpFailure(w, err)
			return
		}
		added = append(added, school.TaskAttachment{ID: metadata.ID, Name: name, MIME: metadata.MIME, Size: metadata.Size})
	}
	removed, err := s.store.SaveTask(r.Context(), a, task, keep, added)
	if err != nil {
		httpFailure(w, err)
		return
	}
	committed = true
	for _, id := range removed {
		if validProofID(id) {
			removeFile(filepath.Join(s.taskFileDir, id))
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) deleteTask(w http.ResponseWriter, r *http.Request) {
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
	if err := s.store.DeleteTask(r.Context(), a, int32(id)); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) setTaskVisibility(w http.ResponseWriter, r *http.Request) {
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
	var request struct {
		Hidden *bool `json:"hidden"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Hidden == nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.SetTaskHidden(r.Context(), a, int32(id), *request.Hidden); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) readTaskAttachment(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id := r.PathValue("id")
	if !validProofID(id) {
		http.NotFound(w, r)
		return
	}
	attachment, err := s.store.TaskAttachment(r.Context(), a, id)
	if err != nil {
		httpFailure(w, err)
		return
	}
	file, err := os.Open(filepath.Join(s.taskFileDir, id))
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpFailure(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", attachment.MIME)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": attachment.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, attachment.Name, time.Time{}, file)
}
