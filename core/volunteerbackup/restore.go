package volunteerbackup

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/errors"
)

// RestoreResult identifies the recovery archive even if the operation fails.
type RestoreResult struct {
	SafetyBackup   Entry `json:"safetyBackup"`
	RolledBack     bool  `json:"rolledBack"`
	RollbackFailed bool  `json:"rollbackFailed"`
}

// Restore verifies and prepares a staging copy, backs up the current installation,
// replaces files and the database, and finalizes authentication before accepting traffic.
func (m *Manager) Restore(ctx context.Context, id string, uploaded bool, finalize func(context.Context) error) (RestoreResult, error) {
	result := RestoreResult{}
	source, err := m.selectedPath(id, uploaded)
	if err != nil {
		return result, err
	}
	_, stage, err := m.load(ctx, source)
	if err != nil {
		return result, err
	}
	preserve := false
	defer func() {
		if !preserve {
			_ = os.RemoveAll(stage)
		}
	}()
	database := filepath.Join(stage, databaseName)
	if err := m.db.PrepareRestoreDatabase(ctx, database); err != nil {
		return result, err
	}
	result.SafetyBackup, err = m.Create(ctx, "pre-restore")
	if err != nil {
		return result, err
	}
	rollbackDatabase := filepath.Join(stage, "before.sqlite3")
	if err := m.db.BackupDatabase(ctx, rollbackDatabase); err != nil {
		return result, err
	}
	journal := recoveryJournal{Stage: filepath.Base(stage), SafetyID: result.SafetyBackup.ID, Phase: "active"}
	if err := writeJSON(m.journalPath(), journal); err != nil {
		return result, err
	}
	preserve = true
	moved := []string{}
	rollback := func(cause error) (RestoreResult, error) {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancel()
		rollbackErr := m.db.RestoreDatabase(rollbackCtx, rollbackDatabase)
		for i := len(moved) - 1; i >= 0; i-- {
			name := moved[i]
			live := filepath.Join(m.data, name)
			old := filepath.Join(stage, "before-"+name)
			if err := os.RemoveAll(live); err != nil {
				if rollbackErr == nil {
					rollbackErr = err
				}
				continue
			}
			if err := os.Rename(old, live); err != nil && rollbackErr == nil {
				rollbackErr = err
			}
		}
		result.RolledBack = rollbackErr == nil
		result.RollbackFailed = rollbackErr != nil
		if rollbackErr == nil {
			if err := m.finishJournal(journal, "rolled-back"); err != nil {
				rollbackErr = err
				result.RolledBack = false
				result.RollbackFailed = true
			}
		}
		if rollbackErr != nil {
			preserve = true
			return result, errors.Wrapf(cause, "restore rollback failed: %v; safety backup %s; retained staging %s", rollbackErr, result.SafetyBackup.ID, stage)
		}
		preserve = false
		return result, cause
	}
	for _, name := range []string{"proofs", "task-files"} {
		live := filepath.Join(m.data, name)
		stat, err := os.Lstat(live)
		if err != nil {
			return rollback(err)
		}
		if !stat.IsDir() || stat.Mode()&os.ModeSymlink != 0 {
			return rollback(errors.New("managed data directory must not be a link"))
		}
		if err := os.Rename(live, filepath.Join(stage, "before-"+name)); err != nil {
			return rollback(err)
		}
		moved = append(moved, name)
		if err := os.Rename(filepath.Join(stage, name), live); err != nil {
			return rollback(err)
		}
	}
	if err := m.db.RestoreDatabase(ctx, database); err != nil {
		return rollback(err)
	}
	if err := finalize(ctx); err != nil {
		return rollback(err)
	}
	if err := m.finishJournal(journal, "committed"); err != nil {
		return rollback(err)
	}
	preserve = false
	return result, nil
}
