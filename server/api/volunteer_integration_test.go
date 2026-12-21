package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	"github.com/usememos/memos/store/db/sqlite"
	volunteersqlite "github.com/usememos/memos/store/volunteer/sqlite"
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
		repository, err := volunteersqlite.Open(ctx, base)
		require.NoError(t, err)
		handler, err := NewAPIService("school-test-secret", p, base).NewVolunteerHandler(ctx, repository)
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
	worksheet := func(workbook []byte) string {
		t.Helper()
		book, err := zip.NewReader(bytes.NewReader(workbook), int64(len(workbook)))
		require.NoError(t, err)
		sheet, err := book.Open("xl/worksheets/sheet1.xml")
		require.NoError(t, err)
		content, err := io.ReadAll(sheet)
		require.NoError(t, err)
		require.NoError(t, sheet.Close())
		return string(content)
	}
	const password = "School-Test-123"
	var signature bytes.Buffer
	signatureImage := image.NewRGBA(image.Rect(0, 0, 10, 10))
	signatureImage.Set(5, 5, color.Black)
	require.NoError(t, png.Encode(&signature, signatureImage))
	login := func(name string) string {
		loginPassword := password
		if name == "student1" || name == "student2" || name == "reviewer1" {
			loginPassword = name
		}
		response := expect(200, "AuthService/SignIn", "", map[string]any{
			"passwordCredentials": map[string]string{"username": name, "password": loginPassword},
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
		return map[string]string{"username": name, "name": name, "password": password, "className": "一班", "phone": "13800138000"}
	}
	for _, name := range []string{"teacher1", "teacher2"} {
		expect(200, "VolunteerService/CreateTeacher", admin, account(name))
	}
	expect(400, "VolunteerService/SubmitRegistration", "", account("student1"))
	missingPhone := account("missing-phone")
	missingPhone["volunteerNumber"] = "000099"
	delete(missingPhone, "phone")
	expect(400, "VolunteerService/SubmitRegistration", "", missingPhone)
	for i, name := range []string{"student1", "student2", "reviewer1"} {
		studentAccount := account(name)
		if i == 0 {
			delete(studentAccount, "className")
		}
		studentAccount["volunteerNumber"] = "00000" + strconv.Itoa(i+1)
		expect(200, "VolunteerService/SubmitRegistration", "", studentAccount)
	}
	duplicate := account("duplicate")
	duplicate["volunteerNumber"] = "000001"
	require.Contains(t, string(expect(400, "VolunteerService/SubmitRegistration", "", duplicate)), "义工号已绑定")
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
	require.Contains(t, string(expect(200, "VolunteerService/GetDashboard", students[0], map[string]any{})), `"volunteerNumber":"000001"`)
	require.Contains(t, string(expect(200, "VolunteerService/GetDashboard", students[0], map[string]any{})), `"phone":"13800138000"`)
	expect(403, "VolunteerService/SetStudentPhone", teacher, map[string]string{"phone": "13800138000"})
	expect(400, "VolunteerService/SetStudentPhone", students[0], map[string]string{"phone": "123"})
	expect(400, "VolunteerService/SubmitRegistration", "", duplicate)
	expect(200, "VolunteerService/BindVolunteerNumber", teacher, map[string]string{"volunteerNumber": "009999"})
	expect(400, "VolunteerService/BindVolunteerNumber", students[1], map[string]string{"volunteerNumber": "000001"})
	reviewer := login("reviewer1")
	expect(403, "VolunteerService/ListReviewerCandidates", reviewer, map[string]any{})
	expect(403, "VolunteerService/ReviewRegistration", reviewer, map[string]any{"registrationId": 4, "approve": true})
	candidates := expect(200, "VolunteerService/ListReviewerCandidates", teacher, map[string]any{})
	var roster struct {
		Students []struct {
			StudentID int
			Username  string
		}
	}
	require.NoError(t, json.Unmarshal(candidates, &roster))
	require.Len(t, roster.Students, 3)
	var reviewerID int
	for _, candidate := range roster.Students {
		if candidate.Username == "reviewer1" {
			reviewerID = candidate.StudentID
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
	task["startsAt"] = now.Add(2 * time.Hour).Format(time.RFC3339)
	task["deadline"] = now.Add(time.Hour).Format(time.RFC3339)
	task["estimatedMinutes"] = 0
	require.Contains(t, string(expect(400, "VolunteerService/PublishTask", teacher, task)), "1 分钟")
	task["estimatedMinutes"] = 60
	expect(200, "VolunteerService/PublishTask", teacher, task)
	const datesPath = "/api/volunteer/activity-dates"
	const attendancePath = "/api/volunteer/tasks/1/attendance.xlsx"
	for _, restricted := range []string{datesPath, attendancePath} {
		code, _ := call("GET", restricted, "", "", nil)
		require.Equal(t, 401, code)
		code, _ = call("GET", restricted, students[0], "", nil)
		require.Equal(t, 403, code)
	}
	code, dates := call("GET", datesPath, otherTeacher, "", nil)
	require.Equal(t, 200, code)
	require.Contains(t, string(dates), "图书整理")
	code, _ = call("GET", attendancePath, otherTeacher, "", nil)
	require.Equal(t, 403, code)
	code, blankRoster := call("GET", attendancePath, admin, "", nil)
	require.Equal(t, 200, code)
	require.Contains(t, worksheet(blankRoster), "报名 0 人")
	expect(400, "VolunteerService/ClaimTask", students[0], map[string]any{"taskId": 1})
	expect(400, "VolunteerService/ClaimTask", students[0], map[string]any{"taskId": 1, "signaturePng": []byte("invalid")})
	var wait sync.WaitGroup
	statuses := make([]int, 2)
	for i, token := range students {
		wait.Go(func() {
			statuses[i], _ = rpc("VolunteerService/ClaimTask", token, map[string]any{"taskId": 1, "signaturePng": signature.Bytes()})
		})
	}
	wait.Wait()
	require.ElementsMatch(t, []int{200, 400}, statuses)
	winner := students[0]
	if statuses[1] == 200 {
		winner = students[1]
	}
	loser := students[0]
	if statuses[0] == 200 {
		loser = students[1]
	}
	code, _ = call("DELETE", "/api/volunteer/enrollments/1", "", "", nil)
	require.Equal(t, 401, code)
	code, _ = call("DELETE", "/api/volunteer/enrollments/1", loser, "", nil)
	require.Equal(t, 409, code)
	code, _ = call("DELETE", "/api/volunteer/enrollments/1", winner, "", nil)
	require.Equal(t, 204, code)
	code, blankRoster = call("GET", attendancePath, admin, "", nil)
	require.Equal(t, 200, code)
	require.Contains(t, worksheet(blankRoster), "报名 0 人")
	code, _ = call("DELETE", "/api/volunteer/enrollments/1", winner, "", nil)
	require.Equal(t, 409, code)
	expect(200, "VolunteerService/ClaimTask", winner, map[string]any{"taskId": 1, "signaturePng": signature.Bytes()})

	allHours := expect(200, "VolunteerService/GetHoursRecords", otherTeacher, map[string]any{})
	require.Contains(t, string(allHours), `"status":"upcoming"`)
	require.Contains(t, string(allHours), `"estimatedHourTenths":10`)
	require.Contains(t, string(allHours), `"studentUsername":"student`)
	require.Contains(t, string(allHours), `"volunteerNumber":"00000`)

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
	code, _ = call("DELETE", "/api/volunteer/enrollments/1", winner, "", nil)
	require.Equal(t, 409, code)
	allHours = expect(200, "VolunteerService/GetHoursRecords", otherTeacher, map[string]any{})
	require.Contains(t, string(allHours), `"status":"submitted"`)
	require.NotContains(t, string(allHours), "proofIds")
	approvedHours := expect(200, "VolunteerService/GetApprovedHours", otherTeacher, map[string]any{})
	require.NotContains(t, string(approvedHours), "enrollmentId")

	dashboard := expect(200, "VolunteerService/GetDashboard", teacher, map[string]any{})
	var view struct {
		Enrollments []struct{ ProofIDs []string }
	}
	require.NoError(t, json.Unmarshal(dashboard, &view))
	require.Len(t, view.Enrollments, 1)
	require.Len(t, view.Enrollments[0].ProofIDs, 1)
	path := "/api/volunteer/proofs/" + view.Enrollments[0].ProofIDs[0]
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
	review["minutes"] = 1441
	require.Contains(t, string(expect(400, "VolunteerService/ReviewCompletion", teacher, review)), "1 分钟")
	review["minutes"] = 72
	expect(200, "VolunteerService/ReviewCompletion", teacher, review)
	expect(400, "VolunteerService/ReviewCompletion", teacher, review)
	winnerView := expect(200, "VolunteerService/GetDashboard", winner, map[string]any{})
	require.Contains(t, string(winnerView), `"totalMinutes":72`)
	approvedHours = expect(200, "VolunteerService/GetApprovedHours", otherTeacher, map[string]any{})
	require.Contains(t, string(approvedHours), `"status":"approved"`)
	require.Contains(t, string(approvedHours), `"totalApprovedHourTenths":12`)
	require.Contains(t, string(approvedHours), `"approvedCount":1`)
	code, attendance := call("GET", attendancePath, teacher, "", nil)
	require.Equal(t, 200, code)
	signInSheet := worksheet(attendance)
	require.Contains(t, signInSheet, "明德书院义工服务签到表")
	require.Contains(t, signInSheet, "时长（小时）")
	require.Contains(t, signInSheet, `t="inlineStr"><is><t xml:space="preserve">00000`)
	require.Contains(t, signInSheet, `<c r="E4" s="4"/><c r="F4" s="4"/><c r="G4" s="5"><v>1.2</v></c>`)
	require.Contains(t, signInSheet, `<mergeCell ref="H4:H14"/>`)

	status, _ = call("PUT", "/api/volunteer/images/icon", winner, "image/png", bytes.NewReader(photo.Bytes()))
	require.Equal(t, 404, status)
	status, _ = call("PUT", "/api/volunteer/images/avatar", winner, "image/png", bytes.NewReader(photo.Bytes()))
	require.Equal(t, 404, status)
	status, _ = call("PUT", "/api/volunteer/images/icon", admin, "image/png", bytes.NewReader(photo.Bytes()))
	require.Equal(t, 404, status)
	status, _ = call("GET", "/api/volunteer/images/avatar", winner, "", nil)
	require.Equal(t, 404, status)

	task["title"] = "校园清洁"
	task["capacity"] = 2
	task["reviewerStudentId"] = 1
	expect(400, "VolunteerService/PublishTask", teacher, task)
	task["reviewerStudentId"] = reviewerID
	expect(200, "VolunteerService/PublishTask", teacher, task)
	expect(200, "VolunteerService/ClaimTask", winner, map[string]any{"taskId": 2, "signaturePng": signature.Bytes()})
	expect(200, "VolunteerService/ClaimTask", reviewer, map[string]any{"taskId": 2, "signaturePng": signature.Bytes()})
	require.Equal(t, 204, submit(winner, "2", false))
	require.Equal(t, 204, submit(reviewer, "3", false))
	delegated := expect(200, "VolunteerService/GetDashboard", reviewer, map[string]any{})
	var queue struct {
		CanReviewDelegatedTasks bool
		DelegatedReviews        []struct {
			ID       int
			ProofIDs []string
		}
	}
	require.NoError(t, json.Unmarshal(delegated, &queue))
	require.True(t, queue.CanReviewDelegatedTasks)
	require.Len(t, queue.DelegatedReviews, 1)
	require.Equal(t, 2, queue.DelegatedReviews[0].ID)
	require.Len(t, queue.DelegatedReviews[0].ProofIDs, 1)
	delegatedProof := "/api/volunteer/proofs/" + queue.DelegatedReviews[0].ProofIDs[0]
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

	task["title"] = "附件测试任务"
	task["coordinates"] = map[string]float64{"latitude": 31.2, "longitude": 121.5}
	task["reviewerStudentId"] = 0
	wav := []byte{82, 73, 70, 70, 38, 0, 0, 0, 87, 65, 86, 69, 102, 109, 116, 32, 16, 0, 0, 0, 1, 0, 1, 0, 64, 31, 0, 0, 128, 62, 0, 0, 2, 0, 16, 0, 100, 97, 116, 97, 2, 0, 0, 0, 0, 0}
	sendTask := func(method, path, token string, keep []string, files map[string][]byte) (int, []byte) {
		var payload bytes.Buffer
		writer := multipart.NewWriter(&payload)
		fields, err := json.Marshal(task)
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("task", string(fields)))
		for _, id := range keep {
			require.NoError(t, writer.WriteField("keep", id))
		}
		for name, contents := range files {
			part, err := writer.CreateFormFile("attachment", name)
			require.NoError(t, err)
			_, err = part.Write(contents)
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())
		return call(method, path, token, writer.FormDataContentType(), &payload)
	}
	status, body = sendTask("POST", "/api/volunteer/tasks", teacher, nil, map[string][]byte{"photo.png": photo.Bytes(), "intro.wav": wav})
	require.Equal(t, 204, status, "%s", body)
	listing := expect(200, "VolunteerService/GetDashboard", winner, map[string]any{})
	var taskView struct {
		Tasks []struct {
			ID          int
			Coordinates struct{ Latitude, Longitude float64 }
			Attachments []struct{ ID, Name, MIME string }
		}
	}
	require.NoError(t, json.Unmarshal(listing, &taskView))
	require.Equal(t, 3, taskView.Tasks[0].ID)
	require.Equal(t, 31.2, taskView.Tasks[0].Coordinates.Latitude)
	require.Len(t, taskView.Tasks[0].Attachments, 2)
	var photoID, wavID string
	for _, file := range taskView.Tasks[0].Attachments {
		if file.Name == "photo.png" {
			photoID = file.ID
			require.Equal(t, "image/png", file.MIME)
		}
		if file.Name == "intro.wav" {
			wavID = file.ID
			require.Equal(t, "audio/wav", file.MIME)
		}
	}
	require.NotEmpty(t, photoID)
	require.NotEmpty(t, wavID)
	status, _ = call("GET", "/api/volunteer/task-files/"+wavID, "", "", nil)
	require.Equal(t, 401, status)
	status, body = call("GET", "/api/volunteer/task-files/"+wavID, winner, "", nil)
	require.Equal(t, 200, status)
	require.Equal(t, wav, body)
	status, _ = sendTask("PUT", "/api/volunteer/tasks/3", otherTeacher, []string{photoID}, nil)
	require.Equal(t, 403, status)
	task["title"] = "修改过的任务"
	delete(task, "coordinates")
	status, body = sendTask("PUT", "/api/volunteer/tasks/3", teacher, []string{photoID}, nil)
	require.Equal(t, 204, status, "%s", body)
	edited := expect(200, "VolunteerService/GetDashboard", winner, map[string]any{})
	require.Contains(t, string(edited), "修改过的任务")
	require.NotContains(t, string(edited), wavID)
	require.NoFileExists(t, filepath.Join(dir, "task-files", wavID))
	expect(200, "VolunteerService/ClaimTask", winner, map[string]any{"taskId": 3, "signaturePng": signature.Bytes()})
	expect(200, "VolunteerService/ClaimTask", reviewer, map[string]any{"taskId": 3, "signaturePng": signature.Bytes()})
	require.Equal(t, 204, submit(winner, "4", false))
	status, _ = call("DELETE", "/api/volunteer/tasks/3", otherTeacher, "", nil)
	require.Equal(t, 403, status)
	status, _ = call("DELETE", "/api/volunteer/tasks/3", teacher, "", nil)
	require.Equal(t, 204, status)
	cancelled := expect(200, "VolunteerService/GetDashboard", reviewer, map[string]any{})
	require.Contains(t, string(cancelled), `"status":"cancelled"`)
	require.NotContains(t, string(cancelled), photoID)
	require.Equal(t, 409, submit(reviewer, "5", false))
	expect(200, "VolunteerService/ReviewCompletion", teacher, map[string]any{"enrollmentId": 4, "approve": true})
	status, _ = call("DELETE", "/api/volunteer/tasks/2", teacher, "", nil)
	require.Equal(t, 204, status)
	credited := expect(200, "VolunteerService/GetApprovedHours", teacher, map[string]any{})
	require.Contains(t, string(credited), "校园清洁")
	require.Contains(t, string(credited), "修改过的任务")

	activityDate := now.Add(10 * time.Hour).Format(time.DateOnly)
	monthlyPath := "/api/volunteer/monthly-attendance?month=" + activityDate[:7]
	status, _ = call("GET", monthlyPath, winner, "", nil)
	require.Equal(t, 403, status)
	status, preview := call("GET", monthlyPath+"&preview=1", teacher, "", nil)
	require.Equal(t, 200, status)
	require.Contains(t, string(preview), `"count":3`)
	status, monthlyWorkbook := call("GET", monthlyPath, teacher, "", nil)
	require.Equal(t, 200, status)
	require.Contains(t, worksheet(monthlyWorkbook), "修改过的任务")
	require.Contains(t, worksheet(monthlyWorkbook), "13800138000")
	previousDay := now.Add(-14 * time.Hour).Format(time.DateOnly)
	month := map[string]string{"startDate": activityDate, "endDate": activityDate}
	expect(403, "VolunteerService/CreateHoursExport", winner, month)
	expect(403, "VolunteerService/ListHoursExports", winner, map[string]any{})
	expect(400, "VolunteerService/CreateHoursExport", teacher, map[string]string{"startDate": previousDay, "endDate": previousDay})
	batch := expect(200, "VolunteerService/CreateHoursExport", teacher, month)
	require.NotContains(t, string(batch), `"proofBy":"李伯威"`)
	require.Contains(t, string(batch), `"state":"pending"`)
	require.Contains(t, string(batch), `"studentCount":1`)
	require.Contains(t, string(batch), `"recordCount":3`)
	expect(400, "VolunteerService/CreateHoursExport", otherTeacher, month)
	const exportPath = "/api/volunteer/hours-exports/1"
	status, _ = call("GET", exportPath, "", "", nil)
	require.Equal(t, 401, status)
	status, _ = call("GET", exportPath, winner, "", nil)
	require.Equal(t, 403, status)
	status, workbook := call("GET", exportPath, teacher, "", nil)
	require.Equal(t, 200, status)
	exportSheet := worksheet(workbook)
	require.Contains(t, exportSheet, `t="inlineStr"><is><t xml:space="preserve">00000`)
	require.Contains(t, exportSheet, `<v>1.2</v>`)
	require.Contains(t, exportSheet, `<v>1.0</v>`)
	require.Contains(t, exportSheet, `<c r="F3" s="8" t="inlineStr">`)
	require.Contains(t, exportSheet, `<c r="G3" s="9" t="inlineStr">`)
	require.Contains(t, exportSheet, `teacher1`)
	require.NotContains(t, exportSheet, `<f>`)
	batchID := map[string]int{"exportId": 1}
	expect(403, "VolunteerService/ArchiveHoursExport", winner, batchID)
	expect(200, "VolunteerService/ArchiveHoursExport", teacher, batchID)
	require.Contains(t, string(expect(200, "VolunteerService/GetHoursRecords", teacher, map[string]any{})), `"exportState":"archived"`)
	expect(400, "VolunteerService/CreateHoursExport", teacher, month)
	expect(403, "VolunteerService/RestoreHoursExport", teacher, batchID)
	expect(200, "VolunteerService/RestoreHoursExport", admin, batchID)
	require.NotContains(t, string(expect(200, "VolunteerService/GetHoursRecords", teacher, map[string]any{})), `"exportState":"archived"`)
	activity := map[string]int{"taskId": 3}
	activityBatch := expect(200, "VolunteerService/CreateHoursExport", teacher, activity)
	require.Contains(t, string(activityBatch), `"taskId":3`)
	require.Contains(t, string(activityBatch), `"taskTitle":"修改过的任务"`)
	require.Contains(t, string(activityBatch), `"recordCount":1`)
	expect(400, "VolunteerService/CreateHoursExport", otherTeacher, activity)
	calendarMonth := activityDate[:7]
	monthBatch := expect(200, "VolunteerService/CreateHoursExport", teacher, map[string]string{"month": calendarMonth})
	require.Contains(t, string(monthBatch), `"month":"`+calendarMonth+`"`)
	require.Contains(t, string(monthBatch), `"recordCount":3`)
	require.Contains(t, string(monthBatch), `"hourTenths":32`)
	status, _ = call("GET", "/api/volunteer/hours-exports/3/package", winner, "", nil)
	require.Equal(t, 403, status)
	status, packagePreview := call("GET", "/api/volunteer/hours-exports/3/package?preview=1", teacher, "", nil)
	require.Equal(t, 200, status)
	require.Contains(t, string(packagePreview), `"count":3`)
	status, packageBytes := call("GET", "/api/volunteer/hours-exports/3/package", teacher, "", nil)
	require.Equal(t, 200, status)
	packageZip, err := zip.NewReader(bytes.NewReader(packageBytes), int64(len(packageBytes)))
	require.NoError(t, err)
	require.Len(t, packageZip.File, 3)
	require.Equal(t, "义工时统计表.xlsx", packageZip.File[0].Name)
	require.Equal(t, "义工服务签到表.xlsx", packageZip.File[1].Name)
	require.Equal(t, "义工时活动申请表.docx", packageZip.File[2].Name)
	readPackageFile := func(file *zip.File) []byte {
		reader, err := file.Open()
		require.NoError(t, err)
		content, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		return content
	}
	packageHours := worksheet(readPackageFile(packageZip.File[0]))
	require.Contains(t, packageHours, `<c r="I3" s="5"/>`)
	for _, kind := range []string{"hours", "attendance", "application"} {
		status, material := call("GET", "/api/volunteer/hours-exports/3/package?file="+kind, teacher, "", nil)
		require.Equal(t, 200, status)
		_, err := zip.NewReader(bytes.NewReader(material), int64(len(material)))
		require.NoError(t, err)
	}
	packageAttendance := worksheet(readPackageFile(packageZip.File[1]))
	require.Contains(t, packageHours, "图书整理")
	require.Contains(t, packageAttendance, "图书整理")
	require.Contains(t, packageAttendance, "学号")
	require.Contains(t, packageAttendance, `<c r="C4" s="2" t="inlineStr"><is><t xml:space="preserve">student`)
	require.Contains(t, packageHours, "修改过的任务")
	require.Contains(t, packageAttendance, "修改过的任务")
	docx := readPackageFile(packageZip.File[2])
	docxZip, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	require.NoError(t, err)
	var docXML string
	for _, file := range docxZip.File {
		if file.Name == "word/document.xml" {
			docXML = string(readPackageFile(file))
		}
	}
	require.NotEmpty(t, docXML)
	require.NotContains(t, docXML, "{month}")
	require.Contains(t, docXML, "3.2")
	status, original := call("GET", exportPath, admin, "", nil)
	require.Equal(t, 200, status)
	require.Equal(t, workbook, original)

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
	require.Contains(t, string(winnerView), `"totalMinutes":192`)

	const revoke = "VolunteerService/RevokeCompletionReview"
	undelegated := map[string]int{"enrollmentId": 1, "reviewRevision": 1}
	delegatedDecision := map[string]int{"enrollmentId": 2, "reviewRevision": 1}
	expect(401, revoke, "", undelegated)
	expect(403, revoke, winner, undelegated)
	expect(403, revoke, reviewer, undelegated)

	// Withdraw one credit from a pending export. That file is invalid and the other credit is released.
	expect(200, revoke, otherTeacher, undelegated)
	expect(400, revoke, otherTeacher, undelegated)
	status, _ = call("GET", "/api/volunteer/hours-exports/3", teacher, "", nil)
	require.Equal(t, 400, status)
	expect(400, "VolunteerService/ArchiveHoursExport", teacher, map[string]int{"exportId": 3})
	require.Contains(t, string(expect(200, "VolunteerService/ListHoursExports", teacher, map[string]any{})), `"invalidatedAt"`)
	status, body = call("GET", path, teacher, "", nil)
	require.Equal(t, 200, status)
	require.Equal(t, photo.Bytes(), body)
	require.Contains(t, string(expect(200, "VolunteerService/GetDashboard", winner, map[string]any{})), `"totalMinutes":120`)
	require.NotContains(t, string(expect(200, "VolunteerService/GetApprovedHours", teacher, map[string]any{})), `"enrollmentId":1,`)
	expect(200, "VolunteerService/ReviewCompletion", teacher, map[string]any{"enrollmentId": 1, "approve": true})
	expect(400, revoke, admin, undelegated)

	// A delegated reviewer can undo a decision on their task. Keep the imported file as an archive.
	reimport := expect(200, "VolunteerService/CreateHoursExport", teacher, map[string]int{"taskId": 2})
	require.Contains(t, string(reimport), `"id":4`)
	importedBatch := map[string]int{"exportId": 4}
	expect(200, "VolunteerService/ArchiveHoursExport", teacher, importedBatch)
	require.Contains(t, string(expect(200, "VolunteerService/ListHoursExports", teacher, map[string]any{})), `"restoreUntil"`)
	expect(403, revoke, reviewer, delegatedDecision)
	expect(200, revoke, admin, delegatedDecision)
	status, _ = call("GET", delegatedProof, reviewer, "", nil)
	require.Equal(t, 200, status)
	expect(200, "VolunteerService/ReviewCompletion", admin, map[string]any{"enrollmentId": 2, "approve": true})
	expect(400, "VolunteerService/CreateHoursExport", teacher, map[string]int{"taskId": 2})

	// Expired batches remain archived and their original workbook is downloadable.
	db := base.GetDriver().GetDB()
	expired := time.Now().UTC().Add(-8 * 24 * time.Hour).Format(time.RFC3339)
	_, err = db.ExecContext(ctx, "UPDATE school_hours_export SET changed_at=? WHERE id=4", expired)
	require.NoError(t, err)
	require.Contains(t, string(expect(400, "VolunteerService/RestoreHoursExport", admin, importedBatch)), "已超过 7 天")
	status, _ = call("GET", "/api/volunteer/hours-exports/4", teacher, "", nil)
	require.Equal(t, 200, status)
	expect(200, revoke, admin, map[string]int{"enrollmentId": 2, "reviewRevision": 2})
	expect(403, "VolunteerService/ReviewCompletion", teacher, map[string]any{"enrollmentId": 2, "reason": "测试退回"})
	expect(200, "VolunteerService/ReviewCompletion", admin, map[string]any{"enrollmentId": 2, "reason": "测试退回"})
	expect(200, revoke, admin, map[string]int{"enrollmentId": 2, "reviewRevision": 3})

	var approvals, returned int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT SUM(status='approved'), SUM(status='returned')
		FROM school_review_revocation WHERE enrollment_id IN (1,2)`).Scan(&approvals, &returned))
	require.Equal(t, 3, approvals)
	require.Equal(t, 1, returned)

	const changePassword = "VolunteerService/ChangePassword"
	const newPassword = "School-New-456"
	change := map[string]string{"currentPassword": password, "newPassword": newPassword}
	expect(401, changePassword, "", change)
	for _, account := range []struct{ name, token string }{
		{"admin", admin}, {"teacher1", teacher}, {"student1", students[0]},
	} {
		currentPassword := password
		if account.name == "student1" {
			currentPassword = account.name
		}
		accountChange := map[string]string{"currentPassword": currentPassword, "newPassword": newPassword}
		wrong := expect(400, changePassword, account.token, map[string]string{"currentPassword": "wrong", "newPassword": newPassword})
		require.Contains(t, string(wrong), "当前密码不正确")
		expect(400, changePassword, account.token, map[string]string{"currentPassword": currentPassword, "newPassword": "short"})
		expect(400, changePassword, account.token, map[string]string{"currentPassword": currentPassword, "newPassword": currentPassword})
		expect(200, changePassword, account.token, accountChange)
		expect(401, "VolunteerService/GetDashboard", account.token, map[string]any{})
		expect(400, "AuthService/SignIn", "", map[string]any{
			"passwordCredentials": map[string]string{"username": account.name, "password": currentPassword},
		})
		expect(200, "AuthService/SignIn", "", map[string]any{
			"passwordCredentials": map[string]string{"username": account.name, "password": newPassword},
		})
	}
	// Another user's credentials remain usable after those three changes.
	login("teacher2")

	freshAdmin := expect(200, "AuthService/SignIn", "", map[string]any{
		"passwordCredentials": map[string]string{"username": "admin", "password": newPassword},
	})
	var adminSession struct{ AccessToken string }
	require.NoError(t, json.Unmarshal(freshAdmin, &adminSession))
	code, _ = call("POST", "/api/volunteer/update", "", "application/octet-stream", nil)
	require.Equal(t, 401, code)
	code, _ = call("POST", "/api/volunteer/update", reviewer, "application/octet-stream", nil)
	require.Equal(t, 403, code)
	code, _ = call("POST", "/api/volunteer/update", adminSession.AccessToken, "application/octet-stream", nil)
	require.Equal(t, 400, code)
	const accountsPath = "/api/volunteer/accounts"
	code, _ = call("GET", accountsPath, otherTeacher, "", nil)
	require.Equal(t, 403, code)
	code, listing = call("GET", accountsPath, adminSession.AccessToken, "", nil)
	require.Equal(t, 200, code)
	var accounts []struct {
		ID       int
		Username string
	}
	require.NoError(t, json.Unmarshal(listing, &accounts))
	for _, account := range accounts {
		accountPath := accountsPath + "/" + strconv.Itoa(account.ID)
		switch account.Username {
		case "admin":
			code, _ = call("DELETE", accountPath, adminSession.AccessToken, "", nil)
			require.Equal(t, 403, code)
		case "student2":
			code, _ = call("POST", accountPath+"/reset-password", otherTeacher, "", nil)
			require.Equal(t, 403, code)
			code, _ = call("POST", accountPath+"/reset-password", adminSession.AccessToken, "", nil)
			require.Equal(t, 204, code)
			expect(401, "VolunteerService/GetDashboard", students[1], map[string]any{})
			login("student2")
		case "teacher2":
			code, _ = call("PUT", accountPath+"/administrator", otherTeacher, "", nil)
			require.Equal(t, 403, code)
			code, _ = call("PUT", accountPath+"/administrator", adminSession.AccessToken, "", nil)
			require.Equal(t, 204, code)
			code, _ = call("GET", accountsPath, otherTeacher, "", nil)
			require.Equal(t, 200, code)
			code, _ = call("DELETE", accountPath, adminSession.AccessToken, "", nil)
			require.Equal(t, 204, code)
			code, _ = call("GET", accountsPath, otherTeacher, "", nil)
			require.Equal(t, 401, code)
		default:
			continue
		}
	}

	t.Run("historical workbook", func(t *testing.T) {
		var data bytes.Buffer
		upload := multipart.NewWriter(&data)
		file, err := upload.CreateFormFile("workbook", "history.xlsx")
		require.NoError(t, err)
		book := zip.NewWriter(file)
		sheet, err := book.Create("xl/worksheets/sheet1.xml")
		require.NoError(t, err)
		_, err = io.WriteString(sheet, `<worksheet><sheetData><row r="2"><c r="B2"><v>义工号</v></c><c r="C2"><v>姓名</v></c><c r="D2"><v>项目名称</v></c><c r="J2"><v>证明人</v></c></row>
 <row r="3"><c r="B3"><v>0000555555</v></c><c r="C3"><v>历史学生</v></c><c r="D3"><v>迎新</v></c><c r="E3"><v>2025/09/01</v></c><c r="F3"><v>09:00</v></c><c r="G3"><v>10:00</v></c><c r="H3"><v>1</v></c><c r="J3"><v>管理员</v></c></row></sheetData></worksheet>`)
		require.NoError(t, err)
		require.NoError(t, book.Close())
		require.NoError(t, upload.Close())
		post := func(query string, expected int) {
			code, body := call("POST", "/api/volunteer/backups/history"+query, adminSession.AccessToken, upload.FormDataContentType(), bytes.NewReader(data.Bytes()))
			require.Equal(t, expected, code, string(body))
			if code == 200 {
				require.Contains(t, string(body), `"Rows":1`)
			}
		}
		post("", 200)
		root := filepath.Join(p.Data, "backups")
		require.NoError(t, os.Rename(root, root+".saved"))
		require.NoError(t, os.WriteFile(root, []byte("blocked"), 0600))
		post("?confirm=1", 500)
		require.NoError(t, os.Remove(root))
		require.NoError(t, os.Rename(root+".saved", root))
		post("?confirm=1", 200)
	})
}
