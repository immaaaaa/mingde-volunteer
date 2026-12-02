package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"

	// Register the JPEG decoder used to validate uploaded activity photos.
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"uuid"

	"connectrpc.com/connect"

	school "github.com/usememos/memos/store/volunteer"
)

const proofLimit = 10 << 20
const smallImageLimit = 512 << 10

func openManagedDirectory(ctx context.Context, dir string, exists func(context.Context, string) (bool, error)) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".upload-") {
			removeFile(filepath.Join(dir, name))
			continue
		}
		if !validProofID(name) {
			continue
		}
		known, err := exists(ctx, name)
		if err != nil {
			return "", err
		}
		if !known {
			removeFile(filepath.Join(dir, name))
		}
	}
	return dir, nil
}

func validProofID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 32 && err == nil
}

func removeFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("could not remove volunteer upload", "error", err)
	}
}

func imageType(r io.Reader, maxPixels int) (string, error) {
	config, format, err := image.DecodeConfig(r)
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > maxPixels/config.Height {
		return "", school.ErrInvalid
	}
	switch format {
	case "jpeg", "png":
		return "image/" + format, nil
	default:
		return "", school.ErrInvalid
	}
}

func (s *volunteerService) saveProof(r io.Reader) (school.Proof, error) {
	return saveManagedFile(s.proofDir, r, proofLimit, func(file io.ReadSeeker) (string, error) {
		return imageType(file, 40_000_000)
	})
}

func saveManagedFile(dir string, r io.Reader, limit int64, validate func(io.ReadSeeker) (string, error)) (school.Proof, error) {
	file, err := os.CreateTemp(dir, ".upload-")
	if err != nil {
		return school.Proof{}, err
	}
	defer removeFile(file.Name())
	defer file.Close()
	size, err := io.Copy(file, io.LimitReader(r, limit+1))
	if err != nil {
		return school.Proof{}, err
	}
	if size < 1 || size > limit {
		return school.Proof{}, school.ErrInvalid
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return school.Proof{}, err
	}
	mime, err := validate(file)
	if err != nil {
		return school.Proof{}, err
	}
	if err := file.Sync(); err != nil {
		return school.Proof{}, err
	}
	if err := file.Close(); err != nil {
		return school.Proof{}, err
	}
	id := strings.ReplaceAll(uuid.NewV4().String(), "-", "")
	if err := os.Rename(file.Name(), filepath.Join(dir, id)); err != nil {
		return school.Proof{}, err
	}
	return school.Proof{ID: id, MIME: mime, Size: int(size)}, nil
}

func httpFailure(w http.ResponseWriter, err error) {
	connectErr, ok := errors.AsType[*connect.Error](err)
	if !ok {
		connectErr, _ = errors.AsType[*connect.Error](serviceError(err))
	}
	var code int
	switch connectErr.Code() {
	case connect.CodeInvalidArgument:
		code = http.StatusBadRequest
	case connect.CodeUnauthenticated:
		code = http.StatusUnauthorized
	case connect.CodePermissionDenied:
		code = http.StatusForbidden
	case connect.CodeFailedPrecondition:
		code = http.StatusConflict
	default:
		code = http.StatusInternalServerError
	}
	http.Error(w, connectErr.Message(), code)
}

func (s *volunteerService) submit(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if a.Role != "student" {
		httpFailure(w, school.ErrForbidden)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 3*proofLimit+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	var proofs []school.Proof
	description := ""
	committed := false
	defer func() {
		if !committed {
			for _, proof := range proofs {
				// A commit can fail ambiguously. Keep a file unless we can confirm it is unreferenced.
				known, err := s.store.HasProof(context.WithoutCancel(r.Context()), proof.ID)
				if err == nil && !known {
					removeFile(filepath.Join(s.proofDir, proof.ID))
				}
			}
		}
	}()
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			httpFailure(w, school.ErrInvalid)
			return
		}
		switch part.FormName() {
		case "description":
			text, err := io.ReadAll(io.LimitReader(part, 10001))
			if err != nil || len(text) > 10000 {
				httpFailure(w, school.ErrInvalid)
				return
			}
			description = strings.TrimSpace(string(text))
		case "proof":
			if len(proofs) == 3 || part.FileName() == "" {
				httpFailure(w, school.ErrInvalid)
				return
			}
			proof, err := s.saveProof(part)
			if err != nil {
				httpFailure(w, err)
				return
			}
			proofs = append(proofs, proof)
		default:
			httpFailure(w, school.ErrInvalid)
			return
		}
	}
	replaced, err := s.store.Submit(r.Context(), a, int32(id), description, proofs)
	if err != nil {
		httpFailure(w, err)
		return
	}
	committed = true
	for _, key := range replaced {
		if validProofID(key) {
			removeFile(filepath.Join(s.proofDir, key))
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) readProof(w http.ResponseWriter, r *http.Request) {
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
	proof, err := s.store.Proof(r.Context(), a, id)
	if err != nil {
		httpFailure(w, err)
		return
	}
	file, err := os.Open(filepath.Join(s.proofDir, id))
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpFailure(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", proof.MIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, id, time.Time{}, file)
}

func imageOwner(kind string, id int32) (int32, bool) {
	switch kind {
	case "avatar":
		return id, true
	case "icon":
		return 0, true
	default:
		return 0, false
	}
}

func (s *volunteerService) readImage(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	kind := r.PathValue("kind")
	id, ok := imageOwner(kind, a.ID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	mime, data, err := s.store.Image(r.Context(), kind, id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func (s *volunteerService) putImage(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	kind := r.PathValue("kind")
	id, ok := imageOwner(kind, a.ID)
	if !ok || (kind == "icon" && a.Role != "admin") {
		httpFailure(w, school.ErrForbidden)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, smallImageLimit))
	if err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	mime, err := imageType(bytes.NewReader(data), 2_000_000)
	if err == nil {
		err = s.store.PutImage(r.Context(), kind, id, mime, data)
	}
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
