package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/usememos/memos/core/volunteerbackup"
	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/server/auth"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
	volunteersqlite "github.com/usememos/memos/store/volunteer/sqlite"
)

func TestVolunteerBackupRestoreAndAuthentication(t *testing.T) {
	ctx := t.Context()
	data := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: data, DSN: filepath.Join(data, "test.db"), Version: "26.12.0"}
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))
	repository, err := volunteersqlite.Open(ctx, base)
	require.NoError(t, err)
	hash, err := bcrypt.GenerateFromPassword([]byte("backup-password"), bcrypt.DefaultCost)
	require.NoError(t, err)
	create := func(name, role string) (school.Actor, string) {
		userRole := store.RoleUser
		if role == "admin" {
			userRole = store.RoleAdmin
		}
		u, err := base.CreateUser(ctx, &store.User{Username: name, Nickname: name, Role: userRole, PasswordHash: string(hash)})
		require.NoError(t, err)
		if role != "admin" {
			_, err = driver.GetDB().ExecContext(ctx, "INSERT INTO school_profile(user_id,role,phone,volunteer_number) VALUES(?,?,'13800138000',?)", u.ID, role, name)
			require.NoError(t, err)
		}
		who, err := repository.Actor(ctx, school.Account{ID: u.ID, Username: name, Admin: role == "admin"})
		require.NoError(t, err)
		token, _, err := auth.GenerateAccessTokenV2(u.ID, name, string(userRole), string(u.RowStatus), u.PasswordHash, []byte("backup-test-secret"))
		require.NoError(t, err)
		return who, token
	}
	admin, adminToken := create("root", "admin")
	teacher, teacherToken := create("teacher", "teacher")
	student, studentToken := create("student", "student")
	service := NewAPIService("backup-test-secret", p, base)
	handler, err := service.NewVolunteerHandler(ctx, repository)
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()
	call := func(method, path, token string, body []byte) (int, []byte) {
		req, err := http.NewRequest(method, server.URL+path, bytes.NewReader(body))
		require.NoError(t, err)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		payload, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, payload
	}
	jsonBody := func(value any) []byte { bytes, err := json.Marshal(value); require.NoError(t, err); return bytes }
	require.NoError(t, repository.EnterHours(ctx, teacher, school.DirectHoursBatch{Title: "备份测试", Description: "说明", StartsAt: "2099-01-02T01:00:00Z", EstimatedMinutes: 60, Entries: []school.DirectHoursEntry{{StudentID: student.ID, Minutes: 60}}}))
	var enrollmentID int32
	require.NoError(t, driver.GetDB().QueryRowContext(ctx, "SELECT id FROM school_enrollment").Scan(&enrollmentID))
	proofID := "11111111111111111111111111111111"
	_, err = driver.GetDB().ExecContext(ctx, "INSERT INTO school_proof VALUES(?,?,'image/png',8)", proofID, enrollmentID)
	require.NoError(t, err)
	proofPath := filepath.Join(data, "proofs", proofID)
	require.NoError(t, os.WriteFile(proofPath, []byte("original"), 0600))
	status, todoPayload := call("GET", "/api/volunteer/todos", studentToken, nil)
	require.Equal(t, 200, status)
	var todos struct {
		Items   []school.Todo `json:"items"`
		Unread  int           `json:"unread"`
		Pending int           `json:"pending"`
	}
	require.NoError(t, json.Unmarshal(todoPayload, &todos))
	require.Equal(t, 1, todos.Unread)
	require.Equal(t, 1, todos.Pending)
	status, _ = call("POST", "/api/volunteer/todos/read", studentToken, jsonBody(map[string]any{"items": []school.TodoReceipt{{Key: todos.Items[0].Key, Version: "forged"}}}))
	require.Equal(t, 204, status)
	_, todoPayload = call("GET", "/api/volunteer/todos", studentToken, nil)
	require.NoError(t, json.Unmarshal(todoPayload, &todos))
	require.Equal(t, 1, todos.Unread)
	status, _ = call("POST", "/api/volunteer/todos/read", studentToken, jsonBody(map[string]any{"items": []school.TodoReceipt{{Key: todos.Items[0].Key, Version: todos.Items[0].Version}}}))
	require.Equal(t, 204, status)
	_, todoPayload = call("GET", "/api/volunteer/todos", studentToken, nil)
	require.NoError(t, json.Unmarshal(todoPayload, &todos))
	require.Zero(t, todos.Unread)
	require.Equal(t, 1, todos.Pending)
	_, todoPayload = call("GET", "/api/volunteer/todos", teacherToken, nil)
	require.NotContains(t, string(todoPayload), "signature:")
	status, _ = call("GET", "/api/volunteer/backups", "", nil)
	require.Equal(t, 401, status)
	status, _ = call("GET", "/api/volunteer/update", "", nil)
	require.Equal(t, 401, status)
	status, _ = call("GET", "/api/volunteer/update", studentToken, nil)
	require.Equal(t, 403, status)
	status, availability := call("GET", "/api/volunteer/update", adminToken, nil)
	require.Equal(t, 200, status)
	supported, reason := volunteerUpdateSupport()
	var updateEnvironment struct {
		Supported bool   `json:"supported"`
		Reason    string `json:"reason"`
	}
	require.NoError(t, json.Unmarshal(availability, &updateEnvironment))
	require.Equal(t, supported, updateEnvironment.Supported)
	require.Equal(t, reason, updateEnvironment.Reason)
	status, _ = call("GET", "/api/volunteer/backups", teacherToken, nil)
	require.Equal(t, 403, status)
	status, _ = call("POST", "/api/volunteer/backups", studentToken, nil)
	require.Equal(t, 403, status)
	status, payload := call("POST", "/api/volunteer/backups", adminToken, nil)
	require.Equal(t, 200, status, string(payload))
	var entry volunteerbackup.Entry
	require.NoError(t, json.Unmarshal(payload, &entry))
	require.Equal(t, 3, entry.Database.Accounts)
	require.Equal(t, int64(60), entry.Database.ApprovedMinutes)
	status, archive := call("GET", "/api/volunteer/backups/"+entry.ID+"/download", adminToken, nil)
	require.Equal(t, 200, status)
	status, _ = call("GET", "/api/volunteer/backups/"+entry.ID+"/download", studentToken, nil)
	require.Equal(t, 403, status)
	require.NoError(t, repository.SetStudentPhone(ctx, student, "13800138001"))
	require.NoError(t, repository.AdjustHours(ctx, admin, enrollmentID, 0, 120, "", true))
	require.NoError(t, os.WriteFile(proofPath, []byte("changed"), 0600))
	restore := map[string]any{"id": entry.ID, "confirmation": "恢复", "password": "wrong"}
	status, _ = call("POST", "/api/volunteer/backups/restore", adminToken, jsonBody(restore))
	require.Equal(t, 400, status)
	restore["password"] = "backup-password"
	status, payload = call("POST", "/api/volunteer/backups/restore", adminToken, jsonBody(restore))
	require.Equal(t, 200, status, string(payload))
	phone, err := repository.StudentPhone(ctx, student)
	require.NoError(t, err)
	require.Equal(t, "13800138000", phone)
	var minutes int
	require.NoError(t, driver.GetDB().QueryRowContext(ctx, "SELECT minutes FROM school_credit WHERE enrollment_id=?", enrollmentID).Scan(&minutes))
	require.Equal(t, 60, minutes)
	file, err := os.ReadFile(proofPath)
	require.NoError(t, err)
	require.Equal(t, "original", string(file))
	status, _ = call("GET", "/api/volunteer/identity", studentToken, nil)
	require.Equal(t, 401, status)
	status, _ = call("POST", "/memos.api.VolunteerService/GetDashboard", adminToken, []byte("{}"))
	require.Equal(t, 401, status)
	status, payload = call("POST", "/memos.api.AuthService/SignIn", "", jsonBody(map[string]any{"passwordCredentials": map[string]string{"username": "root", "password": "backup-password"}}))
	require.Equal(t, 200, status, string(payload))
	var session struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.Unmarshal(payload, &session))
	require.NotEmpty(t, session.AccessToken)
	status, _ = call("GET", "/api/volunteer/backups", session.AccessToken, nil)
	require.Equal(t, 200, status)
	entries, err := service.volunteer.backups.List()
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, "pre-restore", entries[0].Reason)
	status, payload = call("POST", "/api/volunteer/backups/import", session.AccessToken, archive)
	require.Equal(t, 200, status, string(payload))
	var preview volunteerbackup.Preview
	require.NoError(t, json.Unmarshal(payload, &preview))
	require.True(t, preview.Uploaded)
	restore["id"], restore["uploaded"] = preview.Entry.ID, true
	status, payload = call("POST", "/api/volunteer/backups/restore", session.AccessToken, jsonBody(restore))
	require.Equal(t, 200, status, string(payload))
	// A failed finalizer rolls both file contents and database pages back.
	require.NoError(t, repository.SetStudentPhone(ctx, student, "13800138002"))
	require.NoError(t, os.WriteFile(proofPath, []byte("before failure"), 0600))
	result, err := service.volunteer.backups.Restore(ctx, entry.ID, false, func(context.Context) error { return errors.New("injected finalizer failure") })
	require.Error(t, err)
	require.True(t, result.RolledBack)
	require.False(t, result.RollbackFailed)
	phone, err = repository.StudentPhone(ctx, student)
	require.NoError(t, err)
	require.Equal(t, "13800138002", phone)
	file, err = os.ReadFile(proofPath)
	require.NoError(t, err)
	require.Equal(t, "before failure", string(file))
	// An interrupted process keeps its journal and original files for startup recovery.
	require.Panics(t, func() {
		_, _ = service.volunteer.backups.Restore(ctx, entry.ID, false, func(context.Context) error { panic("simulated process interruption") })
	})
	_, err = os.Stat(filepath.Join(data, "backups", "restore-journal.json"))
	require.NoError(t, err)
	recoveredService := NewAPIService(service.Secret, p, base)
	_, err = recoveredService.NewVolunteerHandler(ctx, repository)
	require.NoError(t, err)
	phone, err = repository.StudentPhone(ctx, student)
	require.NoError(t, err)
	require.Equal(t, "13800138002", phone)
	file, err = os.ReadFile(proofPath)
	require.NoError(t, err)
	require.Equal(t, "before failure", string(file))
	_, err = os.Stat(filepath.Join(data, "backups", "restore-journal.json"))
	require.ErrorIs(t, err, os.ErrNotExist)
	_, recoveryStatus := recoveredService.volunteer.backups.Configuration()
	require.Contains(t, recoveryStatus.Error, "异常中断")
	// A valid ZIP with a changed file still fails the per-file checksum.
	original, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	require.NoError(t, err)
	var tampered bytes.Buffer
	writer := zip.NewWriter(&tampered)
	for _, part := range original.File {
		reader, err := part.Open()
		require.NoError(t, err)
		contents, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		if part.Name == "proofs/"+proofID {
			contents = []byte("tampered")
		}
		target, err := writer.Create(part.Name)
		require.NoError(t, err)
		_, err = target.Write(contents)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	_, err = service.volunteer.backups.Import(ctx, bytes.NewReader(tampered.Bytes()))
	require.ErrorIs(t, err, school.ErrInvalid)
	for _, bad := range []string{"../escape", "/absolute", "proofs/../../escape"} {
		var badZip bytes.Buffer
		writer := zip.NewWriter(&badZip)
		part, err := writer.Create(bad)
		require.NoError(t, err)
		_, err = part.Write([]byte("bad"))
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		_, err = service.volunteer.backups.Import(ctx, bytes.NewReader(badZip.Bytes()))
		require.ErrorIs(t, err, school.ErrInvalid)
		require.Contains(t, err.Error(), "非法路径")
	}
	// Retention never removes manual or recovery snapshots.
	require.NoError(t, service.volunteer.backups.Configure(volunteerbackup.Settings{Enabled: true, Time: "02:00", Retain: 2}))
	for range 3 {
		_, err := service.volunteer.backups.Create(ctx, "automatic")
		require.NoError(t, err)
	}
	entries, err = service.volunteer.backups.List()
	require.NoError(t, err)
	automatic := 0
	for _, item := range entries {
		if item.Reason == "automatic" {
			automatic++
		}
	}
	require.Equal(t, 2, automatic)
	local := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	early := time.Date(local.Year(), local.Month(), local.Day(), 1, 59, 0, 0, local.Location())
	require.False(t, service.volunteer.backups.AutomaticDue(early))
	require.True(t, service.volunteer.backups.AutomaticDue(early.Add(time.Minute)))
	require.NoError(t, service.volunteer.backups.RecordResult("automatic", nil))
	require.False(t, service.volunteer.backups.AutomaticDue(early.Add(time.Hour)))
}
