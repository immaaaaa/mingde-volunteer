package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	"github.com/usememos/memos/store/db/sqlite"
)

func TestVolunteerWorkflow(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: dir, DSN: filepath.Join(dir, "school.db")}
	open := func(p *profile.Profile) (*store.Store, *httptest.Server) {
		driver, err := sqlite.NewDB(p)
		require.NoError(t, err)
		base := store.New(driver, p)
		require.NoError(t, base.Migrate(ctx))
		handler, err := NewAPIService("school-test-secret", p, base).NewVolunteerHandler(ctx)
		require.NoError(t, err)
		return base, httptest.NewServer(handler)
	}
	base, server := open(p)
	defer func() {
		server.Close()
		require.NoError(t, base.Close())
	}()

	var host = server.URL
	call := func(method, path, token, mediaType string, body io.Reader) (int, []byte) {
		req, err := http.NewRequest(method, host+path, body)
		if err != nil {
			return -1, []byte(err.Error())
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if mediaType != "" {
			req.Header.Set("Content-Type", mediaType)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return -1, []byte(err.Error())
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			return -1, []byte(err.Error())
		}
		return res.StatusCode, data
	}
	rpc := func(path, token string, body any) (int, []byte) {
		data, err := json.Marshal(body)
		if err != nil {
			return -1, []byte(err.Error())
		}
		return call("POST", "/memos.api."+path, token, "application/json", bytes.NewReader(data))
	}
	expect := func(code int, path, token string, fields any) []byte {
		t.Helper()
		status, response := rpc(path, token, fields)
		require.Equal(t, code, status, "%s: %s", path, response)
		return response
	}
	const password = "School-Test-123"
	login := func(name string) string {
		response := expect(200, "AuthService/SignIn", "", map[string]any{
			"passwordCredentials": map[string]string{"username": name, "password": password},
		})
		var result struct{ AccessToken string }
		require.NoError(t, json.Unmarshal(response, &result))
		require.NotEmpty(t, result.AccessToken)
		return result.AccessToken
	}
	create := map[string]any{"user": map[string]string{"username": "admin", "displayName": "管理员", "password": password}}
	expect(200, "UserService/CreateUser", "", create)
	admin := login("admin")
	expect(404, "UserService/CreateUser", admin, create)
	expect(404, "MemoService/ListMemos", admin, map[string]any{})

	account := func(name string) map[string]string {
		return map[string]string{"username": name, "name": name, "password": password, "className": "一班"}
	}
	for _, name := range []string{"teacher1", "teacher2"} {
		expect(200, "VolunteerService/CreateTeacher", admin, account(name))
	}
	for _, name := range []string{"student1", "student2", "reviewer1"} {
		expect(200, "VolunteerService/SubmitRegistration", "", account(name))
	}
	expect(400, "AuthService/SignIn", "", map[string]any{
		"passwordCredentials": map[string]string{"username": "student1", "password": password},
	})
	teacher, otherTeacher := login("teacher1"), login("teacher2")
	teacherDetails := map[string]string{"faculty": "理学院", "position": "讲师"}
	expect(200, "VolunteerService/UpdateTeacherProfile", teacher, teacherDetails)
	teacherProfile := expect(200, "VolunteerService/GetDashboard", teacher, map[string]any{})
	require.Contains(t, string(teacherProfile), "理学院")
	require.Contains(t, string(teacherProfile), "讲师")
	otherProfile := expect(200, "VolunteerService/GetDashboard", otherTeacher, map[string]any{})
	require.NotContains(t, string(otherProfile), "理学院")
	require.Contains(t, string(teacherProfile), "reviewer1")
	expect(403, "VolunteerService/ReviewRegistration", teacher, map[string]any{"registrationId": 1, "approve": false})
	expect(200, "VolunteerService/ReviewRegistration", teacher, map[string]any{"registrationId": 1, "approve": true})
	for _, id := range []int{2, 3} {
		expect(200, "VolunteerService/ReviewRegistration", admin, map[string]any{"registrationId": id, "approve": true})
	}

	students := []string{login("student1"), login("student2")}
	reviewer := login("reviewer1")
	expect(403, "VolunteerService/ListReviewerCandidates", reviewer, map[string]any{})
	expect(403, "VolunteerService/ReviewRegistration", reviewer, map[string]any{"registrationId": 4, "approve": true})
	candidates := expect(200, "VolunteerService/ListReviewerCandidates", teacher, map[string]any{})
	var roster struct {
		Students []struct {
			StudentId int
			Username  string
		}
	}
	require.NoError(t, json.Unmarshal(candidates, &roster))
	require.Len(t, roster.Students, 3)
	var reviewerID int
	for _, candidate := range roster.Students {
		if candidate.Username == "reviewer1" {
			reviewerID = candidate.StudentId
		}
	}
	require.Positive(t, reviewerID)
	expect(403, "VolunteerService/UpdateTeacherProfile", students[0], teacherDetails)
	expect(403, "VolunteerService/GetHoursRecords", students[0], map[string]any{})
	expect(403, "VolunteerService/GetApprovedHours", students[0], map[string]any{})
	task := map[string]any{
		"title": "图书整理", "description": "协助整理图书", "location": "图书馆",
		"capacity": 1, "estimatedMinutes": 60,
	}
	now := time.Now().UTC()
	task["startsAt"] = now.Add(-time.Hour).Format(time.RFC3339)
	task["deadline"] = now.Add(-2 * time.Hour).Format(time.RFC3339)
	require.Contains(t, string(expect(400, "VolunteerService/PublishTask", teacher, task)), "活动时间必须晚于当前时间")
	task["startsAt"] = now.Add(2 * time.Hour).Format(time.RFC3339)
	require.Contains(t, string(expect(400, "VolunteerService/PublishTask", teacher, task)), "报名截止时间必须晚于当前时间")
	task["deadline"] = now.Add(3 * time.Hour).Format(time.RFC3339)
	require.Contains(t, string(expect(400, "VolunteerService/PublishTask", teacher, task)), "报名截止时间不能晚于活动时间")
	task["deadline"] = now.Add(time.Hour).Format(time.RFC3339)
	task["estimatedMinutes"] = 61
	require.Contains(t, string(expect(400, "VolunteerService/PublishTask", teacher, task)), "0.1")
	task["estimatedMinutes"] = 60
	expect(200, "VolunteerService/PublishTask", teacher, task)
	var wait sync.WaitGroup
	statuses := make([]int, 2)
	for i, token := range students {
		wait.Go(func() {
			statuses[i], _ = rpc("VolunteerService/ClaimTask", token, map[string]int{"taskId": 1})
		})
	}
	wait.Wait()
	require.ElementsMatch(t, []int{200, 400}, statuses)
	winner := students[0]
	if statuses[1] == 200 {
		winner = students[1]
	}

	allHours := expect(200, "VolunteerService/GetHoursRecords", otherTeacher, map[string]any{})
	require.Contains(t, string(allHours), `"status":"upcoming"`)
	require.Contains(t, string(allHours), `"estimatedHourTenths":10`)

	var photo bytes.Buffer
	require.NoError(t, png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	submit := func(token, enrollmentID string, secondInvalid bool) int {
		var payload bytes.Buffer
		writer := multipart.NewWriter(&payload)
		require.NoError(t, writer.WriteField("description", "已完成图书整理"))
		part, err := writer.CreateFormFile("proof", "photo.png")
		require.NoError(t, err)
		_, err = part.Write(photo.Bytes())
		require.NoError(t, err)
		if secondInvalid {
			part, err = writer.CreateFormFile("proof", "invalid.png")
			require.NoError(t, err)
			_, err = part.Write([]byte("not a photo"))
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())
		status, _ := call("POST", "/api/volunteer/enrollments/"+enrollmentID+"/submission", token, writer.FormDataContentType(), &payload)
		return status
	}
	require.Equal(t, 400, submit(winner, "1", true))
	failedFiles, err := os.ReadDir(filepath.Join(dir, "proofs"))
	require.NoError(t, err)
	require.Empty(t, failedFiles)
	require.Equal(t, 204, submit(winner, "1", false))
	allHours = expect(200, "VolunteerService/GetHoursRecords", otherTeacher, map[string]any{})
	require.Contains(t, string(allHours), `"status":"submitted"`)
	require.NotContains(t, string(allHours), "proofIds")
	approvedHours := expect(200, "VolunteerService/GetApprovedHours", otherTeacher, map[string]any{})
	require.NotContains(t, string(approvedHours), "enrollmentId")

	dashboard := expect(200, "VolunteerService/GetDashboard", teacher, map[string]any{})
	var view struct {
		Enrollments []struct{ ProofIds []string }
	}
	require.NoError(t, json.Unmarshal(dashboard, &view))
	require.Len(t, view.Enrollments, 1)
	require.Len(t, view.Enrollments[0].ProofIds, 1)
	path := "/api/volunteer/proofs/" + view.Enrollments[0].ProofIds[0]
	status, _ := call("GET", path, otherTeacher, "", nil)
	require.Equal(t, 403, status)
	status, _ = call("GET", path, reviewer, "", nil)
	require.Equal(t, 403, status)
	status, body := call("GET", path, teacher, "", nil)
	require.Equal(t, 200, status)
	require.Equal(t, photo.Bytes(), body)

	review := map[string]any{"enrollmentId": 1, "approve": true, "minutes": 72}
	expect(403, "VolunteerService/ReviewCompletion", otherTeacher, review)
	expect(403, "VolunteerService/ReviewCompletion", reviewer, review)
	expect(400, "VolunteerService/ReviewCompletion", teacher, review)
	review["reason"] = "临时增补整理工作"
	review["minutes"] = 75
	require.Contains(t, string(expect(400, "VolunteerService/ReviewCompletion", teacher, review)), "0.1")
	review["minutes"] = 72
	expect(200, "VolunteerService/ReviewCompletion", teacher, review)
	expect(400, "VolunteerService/ReviewCompletion", teacher, review)
	winnerView := expect(200, "VolunteerService/GetDashboard", winner, map[string]any{})
	require.Contains(t, string(winnerView), `"totalMinutes":72`)
	approvedHours = expect(200, "VolunteerService/GetApprovedHours", otherTeacher, map[string]any{})
	require.Contains(t, string(approvedHours), `"status":"approved"`)
	require.Contains(t, string(approvedHours), `"totalApprovedHourTenths":12`)
	require.Contains(t, string(approvedHours), `"approvedCount":1`)

	status, _ = call("PUT", "/api/volunteer/images/icon", winner, "image/png", bytes.NewReader(photo.Bytes()))
	require.Equal(t, 403, status)
	status, _ = call("PUT", "/api/volunteer/images/avatar", winner, "image/png", bytes.NewReader(photo.Bytes()))
	require.Equal(t, 204, status)
	status, body = call("GET", "/api/volunteer/images/avatar", winner, "", nil)
	require.Equal(t, 200, status)
	require.Equal(t, photo.Bytes(), body)

	task["title"] = "校园清洁"
	task["capacity"] = 2
	task["reviewerStudentId"] = 1
	expect(400, "VolunteerService/PublishTask", teacher, task)
	task["reviewerStudentId"] = reviewerID
	expect(200, "VolunteerService/PublishTask", teacher, task)
	expect(200, "VolunteerService/ClaimTask", winner, map[string]int{"taskId": 2})
	expect(200, "VolunteerService/ClaimTask", reviewer, map[string]int{"taskId": 2})
	require.Equal(t, 204, submit(winner, "2", false))
	require.Equal(t, 204, submit(reviewer, "3", false))
	delegated := expect(200, "VolunteerService/GetDashboard", reviewer, map[string]any{})
	var queue struct {
		CanReviewDelegatedTasks bool
		DelegatedReviews        []struct {
			Id       int
			ProofIds []string
		}
	}
	require.NoError(t, json.Unmarshal(delegated, &queue))
	require.True(t, queue.CanReviewDelegatedTasks)
	require.Len(t, queue.DelegatedReviews, 1)
	require.Equal(t, 2, queue.DelegatedReviews[0].Id)
	require.Len(t, queue.DelegatedReviews[0].ProofIds, 1)
	delegatedProof := "/api/volunteer/proofs/" + queue.DelegatedReviews[0].ProofIds[0]
	status, _ = call("GET", delegatedProof, reviewer, "", nil)
	require.Equal(t, 200, status)
	expect(403, "VolunteerService/ReviewCompletion", reviewer, map[string]any{"enrollmentId": 3, "approve": true})
	expect(403, "VolunteerService/ReviewCompletion", winner, map[string]any{"enrollmentId": 2, "approve": true})
	expect(200, "VolunteerService/ReviewCompletion", reviewer, map[string]any{"enrollmentId": 2, "approve": true})
	expect(400, "VolunteerService/ReviewCompletion", teacher, map[string]any{"enrollmentId": 2, "approve": true})
	status, _ = call("GET", delegatedProof, reviewer, "", nil)
	require.Equal(t, 403, status)
	var reviewedBy int
	require.NoError(t, base.GetDriver().GetDB().QueryRowContext(ctx, "SELECT reviewed_by FROM school_enrollment WHERE id=2").Scan(&reviewedBy))
	require.Equal(t, reviewerID, reviewedBy)

	server.Close()
	require.NoError(t, base.Close())
	restore := t.TempDir()
	require.NoError(t, os.CopyFS(restore, os.DirFS(dir)))
	p = &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: restore, DSN: filepath.Join(restore, "school.db")}
	base, server = open(p)
	host = server.URL
	status, body = call("GET", path, teacher, "", nil)
	require.Equal(t, 200, status)
	require.Equal(t, photo.Bytes(), body)
	winnerView = expect(200, "VolunteerService/GetDashboard", winner, map[string]any{})
	require.Contains(t, string(winnerView), `"totalMinutes":132`)
}
