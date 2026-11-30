package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/usememos/memos/proto/gen/api"
	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) adjustHours(w http.ResponseWriter, r *http.Request) {
	a, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	var input struct {
		Minutes  int32  `json:"minutes"`
		Revision *int32 `json:"revision"`
		Reason   string `json:"reason"`
		Align    bool   `json:"align"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Revision == nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.store.AdjustHours(r.Context(), a, int32(id), *input.Revision, input.Minutes, input.Reason, input.Align); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) UpdateTeacherProfile(ctx context.Context, req *connect.Request[pb.VolunteerTeacherProfile]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.UpdateTeacherProfile(ctx, a, school.TeacherProfile{
		Faculty: req.Msg.GetFaculty(), Department: req.Msg.GetDepartment(), Position: req.Msg.GetPosition(),
	}))
}

func (s *volunteerService) GetHoursRecords(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[pb.VolunteerHoursRecords], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	records, err := s.store.HoursRecords(ctx, a, false)
	if err != nil {
		return nil, serviceError(err)
	}
	result := &pb.VolunteerHoursRecords{}
	for _, record := range records {
		result.Records = append(result.Records, hourRecordMessage(record))
	}
	return connect.NewResponse(result), nil
}

func (s *volunteerService) GetApprovedHours(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[pb.VolunteerApprovedHours], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	records, err := s.store.HoursRecords(ctx, a, true)
	if err != nil {
		return nil, serviceError(err)
	}
	result := &pb.VolunteerApprovedHours{}
	students := make(map[int32]*pb.VolunteerStudentHours)
	for _, record := range records {
		message := hourRecordMessage(record)
		result.Records = append(result.Records, message)
		result.TotalApprovedHourTenths += message.ApprovedHourTenths
		student := students[record.StudentID]
		if student == nil {
			student = &pb.VolunteerStudentHours{
				StudentId: record.StudentID, StudentName: record.StudentName, ClassName: record.ClassName,
			}
			students[record.StudentID] = student
		}
		student.ApprovedHourTenths += message.ApprovedHourTenths
		student.ApprovedCount++
	}
	for _, student := range students {
		result.Students = append(result.Students, student)
	}
	slices.SortFunc(result.Students, func(a, b *pb.VolunteerStudentHours) int {
		if byHours := cmp.Compare(b.ApprovedHourTenths, a.ApprovedHourTenths); byHours != 0 {
			return byHours
		}
		return cmp.Compare(a.StudentId, b.StudentId)
	})
	return connect.NewResponse(result), nil
}

func hourRecordMessage(r school.HourRecord) *pb.VolunteerHourRecord {
	return &pb.VolunteerHourRecord{
		EnrollmentId: r.EnrollmentID, TaskId: r.TaskID, TaskTitle: r.TaskTitle, StudentId: r.StudentID,
		StudentName: r.StudentName, ClassName: r.ClassName, TeacherId: r.TeacherID, TeacherName: r.TeacherName,
		StartsAt: r.StartsAt, Status: r.Status, EstimatedHourTenths: school.HourTenths(r.EstimatedMinutes),
		ApprovedHourTenths: school.HourTenths(r.ApprovedMinutes), ApprovedAt: r.ApprovedAt, ExportState: r.ExportState,
		StudentUsername: r.StudentUsername, VolunteerNumber: r.VolunteerNumber,
		ReviewRevision: r.ReviewRevision, CanRevokeReview: r.CanRevokeReview,
		CheckIn: r.CheckIn, CheckOut: r.CheckOut,
	}
}
