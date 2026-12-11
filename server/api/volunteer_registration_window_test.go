package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/server/auth"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	volunteersqlite "github.com/usememos/memos/store/volunteer/sqlite"
)

func TestVolunteerRegistrationWindowPermissionsAndAutomaticLogin(t *testing.T) {
	ctx := t.Context()
	data := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: data, DSN: filepath.Join(data, "test.db"), Version: "26.12.1"}
	driver, err := memosqlite.NewDB(p)
	require.NoError(t, err)
	base := store.New(driver, p)
	t.Cleanup(func() { require.NoError(t, base.Close()) })
	require.NoError(t, base.Migrate(ctx))
	repository, err := volunteersqlite.Open(ctx, base)
	require.NoError(t, err)
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.DefaultCost)
	require.NoError(t, err)
	create := func(name string, role store.Role) string {
		u, err := base.CreateUser(ctx, &store.User{Username: name, Nickname: name, Role: role, PasswordHash: string(hash)})
		require.NoError(t, err)
		if role != store.RoleAdmin {
			_, err = driver.GetDB().ExecContext(ctx, "INSERT INTO school_profile(user_id,role) VALUES(?,'teacher')", u.ID)
			require.NoError(t, err)
		}
		token, _, err := auth.GenerateAccessTokenV2(u.ID, name, string(role), string(u.RowStatus), u.PasswordHash, []byte("registration-test-secret"))
		require.NoError(t, err)
		return token
	}
	adminToken, teacherToken := create("admin", store.RoleAdmin), create("teacher", store.RoleUser)
	service := NewAPIService("registration-test-secret", p, base)
	handler, err := service.NewVolunteerHandler(ctx, repository)
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()
	call := func(method, path, token string, value any) (int, http.Header, []byte) {
		body, err := json.Marshal(value)
		require.NoError(t, err)
		req, err := http.NewRequest(method, server.URL+path, bytes.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		payload, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, res.Header, payload
	}
	windowPath := "/api/volunteer/registration-window"
	input := map[string]any{"amount": 5, "unit": "minute"}
	code, _, _ := call("GET", windowPath, "", nil)
	require.Equal(t, 401, code)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		code, _, payload := call(method, windowPath, teacherToken, input)
		require.Equal(t, 200, code, string(payload))
	}
	register := func(name, number string) http.Header {
		code, headers, payload := call("POST", "/memos.api.VolunteerService/SubmitRegistration", "", map[string]string{
			"username": name, "name": "注册测试学生", "volunteerNumber": number, "phone": "13800138000",
		})
		require.Equal(t, 200, code, string(payload))
		return headers
	}
	require.Empty(t, register("2026120701", "R101").Get("X-Volunteer-Registration-Approved"))
	for _, invalid := range []any{
		map[string]any{"amount": 0, "unit": "minute"},
		map[string]any{"amount": 1.5, "unit": "hour"},
		map[string]any{"amount": 1, "unit": "invalid"},
		map[string]any{"amount": int64(1<<63 - 1), "unit": "week"},
	} {
		code, _, _ := call("PUT", windowPath, adminToken, invalid)
		require.Equal(t, 400, code)
	}
	code, _, payload := call("PUT", windowPath, adminToken, map[string]any{"amount": 1, "unit": "week"})
	require.Equal(t, 200, code, string(payload))
	require.Equal(t, "true", register("2026120702", "R102").Get("X-Volunteer-Registration-Approved"))
	code, _, payload = call("POST", "/memos.api.AuthService/SignIn", "", map[string]any{
		"passwordCredentials": map[string]string{"username": "2026120702", "password": "2026120702"},
	})
	require.Equal(t, 200, code, string(payload))
	var login struct{ AccessToken string }
	require.NoError(t, json.Unmarshal(payload, &login))
	require.NotEmpty(t, login.AccessToken)
	code, _, _ = call("DELETE", windowPath, login.AccessToken, nil)
	require.Equal(t, 403, code)
	code, _, payload = call("DELETE", windowPath, adminToken, nil)
	require.Equal(t, 200, code, string(payload))
	require.Empty(t, register("2026120703", "R103").Get("X-Volunteer-Registration-Approved"))
	var pending, approved int
	require.NoError(t, driver.GetDB().QueryRowContext(ctx, "SELECT COUNT(*) FROM school_registration WHERE state='pending'").Scan(&pending))
	require.NoError(t, driver.GetDB().QueryRowContext(ctx, "SELECT COUNT(*) FROM school_registration WHERE state='approved'").Scan(&approved))
	require.Equal(t, 2, pending)
	require.Equal(t, 1, approved)
}
