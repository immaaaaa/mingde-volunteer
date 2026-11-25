package api

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/emptypb"

	volunteer "github.com/usememos/memos/core/volunteer"
	pb "github.com/usememos/memos/proto/gen/api"
	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) CreateHoursExport(ctx context.Context, req *connect.Request[pb.VolunteerCreateHoursExportRequest]) (*connect.Response[pb.VolunteerHoursExport], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	batch, err := volunteer.CreateHoursExport(ctx, s.store, a, volunteer.ExportRequest{
		StartDate: req.Msg.GetStartDate(), EndDate: req.Msg.GetEndDate(), ProofBy: req.Msg.GetProofBy(),
		Month: req.Msg.GetMonth(), TaskID: req.Msg.GetTaskId(),
	})
	if err != nil {
		return nil, serviceError(err)
	}
	return connect.NewResponse(hoursExportMessage(batch)), nil
}

func (s *volunteerService) ListHoursExports(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[pb.VolunteerHoursExports], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	batches, err := s.store.ListHoursExports(ctx, a)
	if err != nil {
		return nil, serviceError(err)
	}
	result := &pb.VolunteerHoursExports{}
	for _, batch := range batches {
		result.Exports = append(result.Exports, hoursExportMessage(batch))
	}
	return connect.NewResponse(result), nil
}

func (s *volunteerService) ArchiveHoursExport(ctx context.Context, req *connect.Request[pb.VolunteerHoursExportRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.ArchiveHoursExport(ctx, a, req.Msg.GetExportId()))
}

func (s *volunteerService) RestoreHoursExport(ctx context.Context, req *connect.Request[pb.VolunteerHoursExportRequest]) (*connect.Response[emptypb.Empty], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return emptyResponse(s.store.RestoreHoursExport(ctx, a, req.Msg.GetExportId()))
}

func hoursExportMessage(b school.HoursExport) *pb.VolunteerHoursExport {
	var restoreUntil string
	if b.State == "archived" {
		if deadline, err := school.HoursArchiveDeadline(b.ChangedAt); err == nil {
			restoreUntil = deadline.Format(time.RFC3339)
		}
	}
	return &pb.VolunteerHoursExport{
		Id: b.ID, StartDate: b.StartDate, EndDate: b.EndDate, ProofBy: b.ProofBy, EnteredBy: b.EnteredBy, CreatedAt: b.CreatedAt,
		RecordCount: b.RecordCount, StudentCount: b.StudentCount, HourTenths: b.HourTenths, State: b.State, ChangedAt: b.ChangedAt,
		Month: b.Month, TaskId: b.TaskID, TaskTitle: b.TaskTitle, RestoreUntil: restoreUntil, InvalidatedAt: b.InvalidatedAt,
	}
}

func (s *volunteerService) downloadHoursExport(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id <= 0 {
		httpFailure(w, school.ErrInvalid)
		return
	}
	batch, rows, err := s.store.HoursExportDownload(r.Context(), actor, int32(id))
	if err != nil {
		httpFailure(w, err)
		return
	}
	data, err := hoursWorkbook(batch, rows)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeWorkbookDownload(w, fmt.Sprintf("义工时_%s_%s_%d.xlsx", batch.StartDate, batch.EndDate, batch.ID), data)
}

func writeWorkbookDownload(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
