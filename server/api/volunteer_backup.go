package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"

	"uuid"

	"golang.org/x/crypto/bcrypt"

	"github.com/usememos/memos/core/volunteerbackup"
	"github.com/usememos/memos/internal/clientip"
	storepb "github.com/usememos/memos/proto/gen/store"
	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

func (s *volunteerService) requireBackupAdmin(r *http.Request) (school.Actor, error) {
	who, err := s.httpActor(r)
	if err != nil {
		return who, err
	}
	if who.Role != "admin" {
		return who, school.ErrForbidden
	}
	return who, nil
}

func (s *volunteerService) listBackups(w http.ResponseWriter, r *http.Request) {
	s.dataMu.RLock()
	defer s.dataMu.RUnlock()
	if _, err := s.requireBackupAdmin(r); err != nil {
		httpFailure(w, err)
		return
	}
	entries, err := s.backups.List()
	if err != nil {
		httpFailure(w, err)
		return
	}
	settings, status := s.backups.Configuration()
	writeVolunteerJSON(w, map[string]any{"entries": entries, "settings": settings, "status": status, "maintenance": s.maintenance.Load()})
}

func (s *volunteerService) backupSettings(w http.ResponseWriter, r *http.Request) {
	s.dataMu.RLock()
	defer s.dataMu.RUnlock()
	if _, err := s.requireBackupAdmin(r); err != nil {
		httpFailure(w, err)
		return
	}
	var settings volunteerbackup.Settings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&settings); err != nil {
		httpFailure(w, school.ErrInvalid)
		return
	}
	if err := s.backups.Configure(settings); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) takeBackupOperation(w http.ResponseWriter) bool {
	if !s.backupOp.TryLock() {
		http.Error(w, "已有备份、恢复或更新操作正在执行，请稍后重试。", http.StatusConflict)
		return false
	}
	return true
}

func (s *volunteerService) recordBackupResult(operation string, err error) {
	if recordErr := s.backups.RecordResult(operation, err); recordErr != nil {
		slog.Error("could not persist backup result", "error", recordErr)
	}
	if err != nil {
		slog.Error("volunteer backup operation failed", "operation", operation, "error", err)
	}
}

func (s *volunteerService) createBackup(w http.ResponseWriter, r *http.Request) {
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if _, err := s.requireBackupAdmin(r); err != nil {
		httpFailure(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	entry, err := s.backups.Create(ctx, "manual")
	s.recordBackupResult("manual", err)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, entry)
}

func (s *volunteerService) importBackup(w http.ResponseWriter, r *http.Request) {
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.RLock()
	defer s.dataMu.RUnlock()
	if _, err := s.requireBackupAdmin(r); err != nil {
		httpFailure(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	preview, err := s.backups.Import(ctx, http.MaxBytesReader(w, r.Body, volunteerbackup.MaxArchiveBytes))
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, preview)
}

func (s *volunteerService) previewBackup(w http.ResponseWriter, r *http.Request) {
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.RLock()
	defer s.dataMu.RUnlock()
	if _, err := s.requireBackupAdmin(r); err != nil {
		httpFailure(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	preview, err := s.backups.Inspect(ctx, r.PathValue("id"), false)
	if err != nil {
		httpFailure(w, err)
		return
	}
	writeVolunteerJSON(w, preview)
}

func (s *volunteerService) downloadBackup(w http.ResponseWriter, r *http.Request) {
	s.dataMu.RLock()
	_, err := s.requireBackupAdmin(r)
	s.dataMu.RUnlock()
	if err != nil {
		httpFailure(w, err)
		return
	}
	path, err := s.backups.ArchivePath(r.PathValue("id"))
	if err != nil {
		httpFailure(w, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		httpFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="volunteer-backup-`+r.PathValue("id")+`.zip"`)
	http.ServeContent(w, r, "backup.zip", stat.ModTime(), file)
}

func (s *volunteerService) deleteBackup(w http.ResponseWriter, r *http.Request) {
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.RLock()
	defer s.dataMu.RUnlock()
	if _, err := s.requireBackupAdmin(r); err != nil {
		httpFailure(w, err)
		return
	}
	if err := s.backups.Delete(r.PathValue("id")); err != nil {
		httpFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *volunteerService) restoreBackup(w http.ResponseWriter, r *http.Request) {
	s.dataMu.RLock()
	_, err := s.requireBackupAdmin(r)
	s.dataMu.RUnlock()
	if err != nil {
		httpFailure(w, err)
		return
	}
	var input struct {
		ID           string `json:"id"`
		Uploaded     bool   `json:"uploaded"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil || input.Confirmation != "恢复" || len(input.Password) > 72 {
		httpFailure(w, school.InvalidInput("请填写当前密码，并输入“恢复”确认覆盖数据"))
		return
	}
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	who, err := s.requireBackupAdmin(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	user, err := s.api.Store.GetUser(r.Context(), &store.FindUser{ID: &who.ID})
	if err != nil {
		httpFailure(w, err)
		return
	}
	if user == nil {
		httpFailure(w, school.ErrForbidden)
		return
	}
	attempt, err := s.api.reserveSignIn(clientip.FromContext(r.Context()), user.Username)
	if err != nil {
		httpFailure(w, convertGRPCError(err))
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)) != nil {
		httpFailure(w, school.InvalidInput("当前密码不正确"))
		return
	}
	attempt.succeeded()
	s.maintenance.Store(true)
	clearMaintenance := false
	defer func() {
		if clearMaintenance {
			s.maintenance.Store(false)
		}
	}()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	oldSecret := s.api.Secret
	result, err := s.backups.Restore(ctx, input.ID, input.Uploaded, s.finalizeRestore)
	clearMaintenance = !result.RollbackFailed
	if err != nil {
		s.api.Store.InvalidateCaches(ctx)
		s.api.Secret = oldSecret
		if refreshErr := s.refreshAuth(); refreshErr != nil {
			clearMaintenance = false
			slog.Error("could not restore authentication handlers", "error", refreshErr)
		}
		if result.RollbackFailed {
			clearMaintenance = false
		}
		s.recordBackupResult("restore", err)
		if result.RolledBack {
			http.Error(w, "恢复失败，已回滚到恢复前的数据，安全备份已保留。", http.StatusInternalServerError)
		} else if result.RollbackFailed {
			http.Error(w, "恢复未完成，系统保持维护状态。请使用恢复前安全备份进行人工恢复。", http.StatusServiceUnavailable)
		} else {
			httpFailure(w, err)
		}
		return
	}
	s.recordBackupResult("restore", nil)
	writeVolunteerJSON(w, map[string]any{"restored": true, "safetyBackup": result.SafetyBackup})
}

func (s *volunteerService) finalizeRestore(ctx context.Context) error {
	s.api.Store.InvalidateCaches(ctx)
	basic, err := s.api.Store.GetInstanceBasicSetting(ctx)
	if err != nil {
		return err
	}
	basic.SecretKey = uuid.NewV4().String()
	if _, err := s.api.Store.UpsertInstanceSetting(ctx, &storepb.InstanceSetting{Key: storepb.InstanceSettingKey_BASIC, Value: &storepb.InstanceSetting_BasicSetting{BasicSetting: basic}}); err != nil {
		return err
	}
	if _, err := s.api.Store.GetDriver().GetDB().ExecContext(ctx, "DELETE FROM user_setting WHERE key IN ('REFRESH_TOKENS','PERSONAL_ACCESS_TOKENS')"); err != nil {
		return err
	}
	s.api.Store.InvalidateCaches(ctx)
	s.api.Secret = basic.SecretKey
	return s.refreshAuth()
}
