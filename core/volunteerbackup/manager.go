// Package volunteerbackup manages complete, verified school data snapshots.
package volunteerbackup

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/pkg/errors"

	school "github.com/usememos/memos/store/volunteer"
)

// Database provides the SQLite-specific snapshot and restore operations.
type Database interface {
	BackupDatabase(context.Context, string) error
	InspectBackupDatabase(context.Context, string) (school.BackupDatabaseInfo, error)
	BackupFileReferences(context.Context, string) ([]string, error)
	PrepareRestoreDatabase(context.Context, string) error
	RestoreDatabase(context.Context, string) error
}

// Entry is safe-to-display backup metadata; archive contents require admin access.
type Entry struct {
	ID                 string                    `json:"id"`
	CreatedAt          string                    `json:"createdAt"`
	Reason             string                    `json:"reason"`
	ApplicationVersion string                    `json:"applicationVersion"`
	Bytes              int64                     `json:"bytes"`
	SHA256             string                    `json:"sha256"`
	Database           school.BackupDatabaseInfo `json:"database"`
}

// Settings controls daily backups in Beijing time.
type Settings struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"`
	Retain  int    `json:"retain"`
}

// Status keeps the last failure visible until an administrator acknowledges it or an operation succeeds.
type Status struct {
	LastAutomaticDay string `json:"lastAutomaticDay"`
	Error            string `json:"error"`
	FailedAt         string `json:"failedAt"`
	Operation        string `json:"operation"`
}

// Manager stores archives under the application's writable data directory.
// Its caller serializes archive mutations; settings/status have their own lock.
type Manager struct {
	data, root, version string
	db                  Database
	mu                  sync.Mutex
	settings            Settings
	status              Status
}

// Open initializes the backup directory without inspecting or changing business records.
func Open(data, version string, db Database) (*Manager, error) {
	m := &Manager{data: data, root: filepath.Join(data, "backups"), version: version, db: db, settings: Settings{Enabled: true, Time: "02:00", Retain: 7}}
	if err := os.MkdirAll(filepath.Join(m.root, "imports"), 0700); err != nil {
		return nil, err
	}
	for name, target := range map[string]any{"settings.json": &m.settings, "status.json": &m.status} {
		bytes, err := os.ReadFile(filepath.Join(m.root, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(bytes, target); err != nil {
			return nil, errors.Wrap(err, "read backup configuration")
		}
	}
	if err := validateSettings(m.settings); err != nil {
		return nil, err
	}
	return m, nil
}

func validateSettings(s Settings) error {
	if _, err := time.Parse("15:04", s.Time); err != nil || len(s.Time) != 5 || s.Retain < 1 || s.Retain > 30 {
		return school.InvalidInput("请选择有效的备份时间和 1–30 份保留数量")
	}
	return nil
}

// Configuration returns a consistent copy of schedule and last operation state.
func (m *Manager) Configuration() (Settings, Status) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings, m.status
}

// Configure persists schedule changes before making them active.
func (m *Manager) Configure(s Settings) error {
	if err := validateSettings(s); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := writeJSON(filepath.Join(m.root, "settings.json"), s); err != nil {
		return err
	}
	m.settings = s
	return nil
}

// RecordResult persists an operation failure for the administrator's todo list.
func (m *Manager) RecordResult(operation string, err error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.status
	if err != nil {
		next.Error = err.Error()
		next.Operation = operation
		next.FailedAt = time.Now().UTC().Format(time.RFC3339Nano)
	} else {
		next.Error = ""
		next.FailedAt = ""
		next.Operation = ""
	}
	if err == nil && operation == "automatic" {
		next.LastAutomaticDay = beijing(time.Now()).Format(time.DateOnly)
	}
	if err := writeJSON(filepath.Join(m.root, "status.json"), next); err != nil {
		return err
	}
	m.status = next
	return nil
}

// AutomaticDue runs at most once per successful Beijing calendar day.
func (m *Manager) AutomaticDue(now time.Time) bool {
	s, status := m.Configuration()
	local := beijing(now)
	return s.Enabled && local.Format("15:04") >= s.Time && local.Format(time.DateOnly) != status.LastAutomaticDay
}

func beijing(now time.Time) time.Time { return now.In(time.FixedZone("Asia/Shanghai", 8*60*60)) }
func newID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes[:])
}

func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// ArchivePath resolves only IDs generated by this manager.
func (m *Manager) ArchivePath(id string) (string, error) {
	if !validID(id) {
		return "", school.InvalidInput("找不到该备份")
	}
	return filepath.Join(m.root, id+".zip"), nil
}

// List returns completed server backups; uploads and staging files remain hidden.
func (m *Manager) List() ([]Entry, error) {
	files, err := os.ReadDir(m.root)
	if err != nil {
		return nil, err
	}
	result := []Entry{}
	for _, file := range files {
		name := file.Name()
		if len(name) != 37 || filepath.Ext(name) != ".json" || !validID(name[:32]) {
			continue
		}
		bytes, err := os.ReadFile(filepath.Join(m.root, name))
		if err != nil {
			return nil, err
		}
		var entry Entry
		if err := json.Unmarshal(bytes, &entry); err != nil {
			return nil, err
		}
		if entry.ID != name[:32] {
			return nil, errors.New("backup metadata ID mismatch")
		}
		result = append(result, entry)
	}
	slices.SortFunc(result, func(a, b Entry) int { return cmp.Compare(b.CreatedAt, a.CreatedAt) })
	return result, nil
}

// Delete removes a selected completed archive and its metadata.
func (m *Manager) Delete(id string) error {
	path, err := m.ArchivePath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return os.Remove(filepath.Join(m.root, id+".json"))
}

func (m *Manager) retainAutomatic() error {
	entries, err := m.List()
	if err != nil {
		return err
	}
	s, _ := m.Configuration()
	kept := 0
	for _, entry := range entries {
		if entry.Reason != "automatic" {
			continue
		}
		kept++
		if kept > s.Retain {
			if err := m.Delete(entry.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeJSON(path string, value any) error {
	bytes, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".metadata-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(bytes); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
