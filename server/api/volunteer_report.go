package api

import (
	"cmp"
	"context"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/usememos/memos/proto/gen/api"
	school "github.com/usememos/memos/store/volunteer"
)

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
	type studentTotal struct {
		row     *pb.VolunteerStudentHours
		minutes int64
	}
	students := make(map[int32]*studentTotal)
	var total int64
	for _, record := range records {
		message := hourRecordMessage(record)
		result.Records = append(result.Records, message)
		result.HasLegacyCredits = result.HasLegacyCredits || message.LegacyApprovedMinutes != nil
		total += int64(record.ApprovedMinutes)
		student := students[record.StudentID]
		if student == nil {
			student = &studentTotal{row: &pb.VolunteerStudentHours{
				StudentId: record.StudentID, StudentName: record.StudentName, ClassName: record.ClassName,
			}}
			students[record.StudentID] = student
		}
		student.minutes += int64(record.ApprovedMinutes)
		student.row.ApprovedCount++
	}
	result.TotalApprovedHourTenths = school.HourTenths(total)
	for _, student := range students {
		student.row.ApprovedHourTenths = school.HourTenths(student.minutes)
		result.Students = append(result.Students, student.row)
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
	record := &pb.VolunteerHourRecord{
		EnrollmentId: r.EnrollmentID, TaskId: r.TaskID, TaskTitle: r.TaskTitle, StudentId: r.StudentID,
		StudentName: r.StudentName, ClassName: r.ClassName, TeacherId: r.TeacherID, TeacherName: r.TeacherName,
		StartsAt: r.StartsAt, Status: r.Status, EstimatedHourTenths: school.HourTenths(int64(r.EstimatedMinutes)),
		ApprovedHourTenths: school.HourTenths(int64(r.ApprovedMinutes)), ApprovedAt: r.ApprovedAt,
	}
	if r.ApprovedMinutes%6 != 0 {
		record.LegacyApprovedMinutes = &r.ApprovedMinutes
	}
	return record
}
