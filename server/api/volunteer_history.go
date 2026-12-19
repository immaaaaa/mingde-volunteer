package api

import (
	"io"
	"net/http"

	"github.com/usememos/memos/core/volunteer"
	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) importHistory(w http.ResponseWriter, r *http.Request) {
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.RLock()
	who, err := s.requireBackupAdmin(r)
	s.dataMu.RUnlock()
	if err != nil {
		httpFailure(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 24<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "无法读取文件，请上传 8 MB 以内的统计表", http.StatusBadRequest)
		return
	}
	var rows []school.HistoryRow
	for {
		part, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil || part.FormName() != "workbook" {
			http.Error(w, "统计表上传失败", 400)
			return
		}
		data, e := io.ReadAll(io.LimitReader(part, (8<<20)+1))
		if e != nil || len(data) > 8<<20 {
			http.Error(w, "单份文件不能超过 8 MB", 400)
			return
		}
		batch, err := volunteer.ReadHistory(data)
		if err != nil {
			httpFailure(w, err)
			return
		}
		rows = append(rows, batch...)
		if len(rows) > 10000 {
			http.Error(w, "每次最多导入一万条", 400)
			return
		}
	}
	if len(rows) == 0 {
		http.Error(w, "请选择统计表", 400)
		return
	}
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	ctx := r.Context()
	preview, err := s.store.ImportHistory(ctx, who, rows, false)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if r.URL.Query().Get("confirm") == "1" && preview.Rows > 0 {
		_, err = s.backups.Create(ctx, "manual")
		s.recordBackupResult("manual", err)
		if err != nil {
			httpFailure(w, err)
			return
		}
		preview, err = s.store.ImportHistory(ctx, who, rows, true)
		if err != nil {
			httpFailure(w, err)
			return
		}
	}
	writeVolunteerJSON(w, preview)
}
