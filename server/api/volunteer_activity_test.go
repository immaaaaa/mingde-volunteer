package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/server/auth"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
	volunteersqlite "github.com/usememos/memos/store/volunteer/sqlite"
)

func TestPublicActivityInvitationValidatesSignaturesAndCannotApprove(t *testing.T) {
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
	user, err := base.CreateUser(ctx, &store.User{Username: "admin", Nickname: "管理老师", Role: store.RoleAdmin})
	require.NoError(t, err)
	token, _, err := auth.GenerateAccessTokenV2(user.ID, user.Username, string(user.Role), string(user.RowStatus), user.PasswordHash, []byte("activity-test-secret"))
	require.NoError(t, err)
	actor, err := repository.Actor(ctx, school.Account{ID: user.ID, Admin: true})
	require.NoError(t, err)
	_, err = repository.SaveTask(ctx, actor, school.Task{Title: "测试活动", Description: "公开的活动说明", Location: "书院", StartsAt: "2099-01-02T00:00:00Z", Deadline: "2099-01-01T00:00:00Z", Capacity: 10, EstimatedMinutes: 60}, nil, nil)
	require.NoError(t, err)
	service := NewAPIService("activity-test-secret", p, base)
	handler, err := service.NewVolunteerHandler(ctx, repository)
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()
	call := func(method, path, credential string, input any) (int, http.Header, []byte) {
		body, err := json.Marshal(input)
		require.NoError(t, err)
		req, err := http.NewRequest(method, server.URL+path, bytes.NewReader(body))
		require.NoError(t, err)
		if credential != "" {
			req.Header.Set("Authorization", "Bearer "+credential)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		payload, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, res.Header, payload
	}
	code, _, _ := call("GET", "/api/volunteer/activities/1", "", nil)
	require.Equal(t, 401, code)
	code, _, result := call("POST", "/api/volunteer/activities/1/invitation", token, map[string]string{"expiresAt": time.Now().Add(time.Hour).Format(time.RFC3339)})
	require.Equal(t, 200, code, string(result))
	var created struct{ Path string }
	require.NoError(t, json.Unmarshal(result, &created))
	path := "/api/volunteer/invitations/" + created.Path[len("/join/"):]
	code, headers, result := call("GET", path, "", nil)
	require.Equal(t, 200, code, string(result))
	require.Equal(t, "no-referrer", headers.Get("Referrer-Policy"))
	require.NotContains(t, string(result), "records")
	require.NotContains(t, string(result), "token_hash")
	input := school.InvitationSubmission{Name: "链接填写者", StudentNumber: "0000001234", VolunteerNumber: "0000056789", Phone: "13800138000", CheckIn: "2099-01-02T00:00:00Z", CheckOut: "2099-01-02T01:00:00Z", Minutes: 60}
	code, _, _ = call("POST", path, "", input)
	require.Equal(t, 400, code, "a signature is mandatory")
	input.Signature = []byte("not-png")
	code, _, _ = call("POST", path, "", input)
	require.Equal(t, 400, code)
	var signature bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	img.Set(3, 3, color.Black)
	require.NoError(t, png.Encode(&signature, img))
	input.Signature = signature.Bytes()
	forged, err := json.Marshal(input)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(forged, &fields))
	fields["status"] = "approved"
	code, _, _ = call("POST", path, "", fields)
	require.Equal(t, 400, code, "public callers cannot choose review status")
	code, _, result = call("POST", path, "", input)
	require.Equal(t, 200, code, string(result))
	require.Contains(t, string(result), `"status":"pending"`)
	code, _, result = call("GET", "/api/volunteer/activities/1", token, nil)
	require.Equal(t, 200, code)
	require.Contains(t, string(result), "0000001234")
	require.Contains(t, string(result), `"canReview":true`)
	require.Contains(t, string(result), `"canEdit":true`)
	edit := school.ParticipantTimeEdit{CheckIn: input.CheckIn, CheckOut: "2099-01-02T02:05:00Z", Minutes: 125, ExpectedCheckIn: input.CheckIn, ExpectedCheckOut: input.CheckOut, ExpectedMinutes: 60, ExpectedStatus: "pending"}
	code, _, _ = call("PUT", "/api/volunteer/activities/1/participants/invitation/1/times", "", edit)
	require.Equal(t, 401, code)
	code, _, result = call("PUT", "/api/volunteer/activities/1/participants/invitation/1/times", token, edit)
	require.Equal(t, 204, code, string(result))
	code, _, result = call("GET", "/api/volunteer/activities/pending-invitations", token, nil)
	require.Equal(t, 200, code)
	require.Contains(t, string(result), "0000001234")
	code, _, _ = call("GET", "/api/volunteer/activities/pending-invitations", "", nil)
	require.Equal(t, 401, code)
	code, _, _ = call("POST", "/api/volunteer/activities/1/submissions/1/review", "", school.InvitationReview{Approve: true})
	require.Equal(t, 401, code)
	code, _, _ = call("DELETE", "/api/volunteer/activities/1/participants/invitation/1", "", nil)
	require.Equal(t, 401, code)
	code, _, result = call("DELETE", "/api/volunteer/activities/1/participants/invitation/1", token, nil)
	require.Equal(t, 204, code, string(result))
	code, _, result = call("GET", "/api/volunteer/activities/1", token, nil)
	require.Equal(t, 200, code)
	require.NotContains(t, string(result), "0000001234")
	code, _, _ = call("DELETE", "/api/volunteer/activities/1/invitation", token, nil)
	require.Equal(t, 204, code)
	code, _, _ = call("POST", path, "", input)
	require.Equal(t, 400, code)
}
