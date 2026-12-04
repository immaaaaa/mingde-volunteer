package volunteerbackup

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"
)

type recoveryJournal struct {
	Stage    string `json:"stage"`
	SafetyID string `json:"safetyId"`
	Phase    string `json:"phase"`
}

func (m *Manager) journalPath() string { return filepath.Join(m.root, "restore-journal.json") }

func (m *Manager) finishJournal(journal recoveryJournal, phase string) error {
	journal.Phase = phase
	if err := writeJSON(m.journalPath(), journal); err != nil {
		return err
	}
	if err := os.Remove(m.journalPath()); err != nil {
		slog.Warn("completed restore journal retained for startup cleanup", "error", err)
	}
	return nil
}

// Recover completes a pending rollback before file cleanup or HTTP serving starts.
func (m *Manager) Recover(ctx context.Context) (bool, error) {
	bytes, err := os.ReadFile(m.journalPath())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var journal recoveryJournal
	if err := json.Unmarshal(bytes, &journal); err != nil {
		return false, errors.Wrap(err, "read restore recovery journal")
	}
	if filepath.Base(journal.Stage) != journal.Stage || !strings.HasPrefix(journal.Stage, ".restore-") || !validID(journal.SafetyID) {
		return false, errors.New("invalid restore recovery journal")
	}
	stage := filepath.Join(m.root, journal.Stage)
	if stat, err := os.Lstat(stage); err == nil && (!stat.IsDir() || stat.Mode()&os.ModeSymlink != 0) {
		return false, errors.New("restore recovery directory must not be a link")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if journal.Phase == "committed" || journal.Phase == "rolled-back" {
		if err := os.RemoveAll(stage); err != nil {
			return false, err
		}
		return false, os.Remove(m.journalPath())
	}
	if journal.Phase != "active" {
		return false, errors.New("unknown restore recovery phase")
	}
	database := filepath.Join(stage, "before.sqlite3")
	if err := m.db.PrepareRestoreDatabase(ctx, database); err != nil {
		return false, errors.Wrapf(err, "prepare interrupted restore recovery; safety backup %s", journal.SafetyID)
	}
	if err := m.db.RestoreDatabase(ctx, database); err != nil {
		return false, errors.Wrap(err, "recover interrupted database restore")
	}
	for _, name := range []string{"proofs", "task-files"} {
		old := filepath.Join(stage, "before-"+name)
		stat, err := os.Lstat(old)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !stat.IsDir() || stat.Mode()&os.ModeSymlink != 0 {
			return false, errors.New("invalid rollback data directory")
		}
		live := filepath.Join(m.data, name)
		if err := os.RemoveAll(live); err != nil {
			return false, err
		}
		if err := os.Rename(old, live); err != nil {
			return false, err
		}
	}
	if err := m.finishJournal(journal, "rolled-back"); err != nil {
		return false, err
	}
	if err := os.RemoveAll(stage); err != nil {
		return false, err
	}
	if err := m.RecordResult("restore", errors.New("上次恢复异常中断，已自动回滚到恢复前数据，请核对安全备份")); err != nil {
		return true, err
	}
	return true, nil
}
