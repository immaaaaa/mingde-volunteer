package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"

	"github.com/pkg/errors"
	modernsqlite "modernc.org/sqlite"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
)

// BackupDatabase takes an online SQLite snapshot, including committed WAL pages.
func (s *Store) BackupDatabase(ctx context.Context, destination string) error {
	return s.copyDatabase(ctx, destination, false)
}

// RestoreDatabase replaces the live database using SQLite's online restore API.
// The caller must quiesce application requests and invalidate caches afterwards.
func (s *Store) RestoreDatabase(ctx context.Context, source string) error {
	return s.copyDatabase(ctx, source, true)
}

func (s *Store) copyDatabase(ctx context.Context, path string, restore bool) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(raw any) error {
		driver, ok := raw.(interface {
			NewBackup(string) (*modernsqlite.Backup, error)
			NewRestore(string) (*modernsqlite.Backup, error)
		})
		if !ok {
			return errors.New("SQLite online backup is unavailable")
		}
		var backup *modernsqlite.Backup
		if restore {
			backup, err = driver.NewRestore(path + "?mode=ro")
		} else {
			backup, err = driver.NewBackup(path)
		}
		if err != nil {
			return err
		}
		finished := false
		defer func() {
			if !finished {
				_ = backup.Finish()
			}
		}()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			more, err := backup.Step(128)
			if err != nil {
				return err
			}
			if !more {
				break
			}
		}
		err = backup.Finish()
		finished = true
		return err
	})
}

func foundationSchema(ctx context.Context, db *sql.DB) (string, error) {
	var value string
	if err := db.QueryRowContext(ctx, "SELECT value FROM system_setting WHERE name='BASIC'").Scan(&value); err != nil {
		return "", err
	}
	var setting struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal([]byte(value), &setting); err != nil {
		return "", err
	}
	if setting.SchemaVersion == "" {
		return "", errors.New("database schema version is missing")
	}
	return setting.SchemaVersion, nil
}

// InspectBackupDatabase validates integrity, references, schema compatibility and record counts.
func (s *Store) InspectBackupDatabase(ctx context.Context, path string) (school.BackupDatabaseInfo, error) {
	info := school.BackupDatabaseInfo{}
	db, err := sql.Open("sqlite", path+"?mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)")
	if err != nil {
		return info, err
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return info, school.InvalidInput("备份数据库损坏或格式无效")
	}
	if integrity != "ok" {
		return info, school.InvalidInput("备份数据库完整性校验失败")
	}
	if err := db.QueryRowContext(ctx, "SELECT MAX(version) FROM school_schema").Scan(&info.SchoolSchema); err != nil {
		return info, school.InvalidInput("备份不包含本系统数据")
	}
	if info.SchoolSchema < 9 || info.SchoolSchema > len(schoolMigrations()) {
		return info, school.InvalidInput("备份版本与当前程序不兼容")
	}
	info.FoundationSchema, err = foundationSchema(ctx, db)
	if err != nil {
		return info, err
	}
	current, err := foundationSchema(ctx, s.db)
	if err != nil {
		return info, err
	}
	if current != info.FoundationSchema {
		return info, school.InvalidInput("备份的基础数据库版本与当前程序不兼容")
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return info, err
	}
	defer rows.Close()
	invalid := rows.Next()
	rowErr := rows.Err()
	if err := rows.Close(); err != nil {
		return info, err
	}
	if rowErr != nil {
		return info, rowErr
	}
	if invalid {
		return info, school.InvalidInput("备份中的数据关联不完整")
	}
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM user WHERE row_status='NORMAL'),(SELECT COUNT(*) FROM school_task WHERE deleted_at IS NULL),(SELECT COUNT(*) FROM school_credit),(SELECT COALESCE(SUM(minutes),0) FROM school_credit)`).Scan(&info.Accounts, &info.Activities, &info.ApprovedRecords, &info.ApprovedMinutes); err != nil {
		return info, err
	}
	return info, nil
}

// PrepareRestoreDatabase upgrades a verified staging copy without touching live data.
func (*Store) PrepareRestoreDatabase(ctx context.Context, path string) error {
	p := &profile.Profile{Driver: "sqlite", SQLiteForeignKeys: true, Data: filepath.Dir(path), DSN: path}
	driver, err := memosqlite.NewDB(p)
	if err != nil {
		return err
	}
	base := store.New(driver, p)
	defer base.Close()
	_, err = Open(ctx, base)
	return err
}

// BackupFileReferences lists disk-backed files referenced by the snapshot itself.
func (*Store) BackupFileReferences(ctx context.Context, path string) ([]string, error) {
	db, err := sql.Open("sqlite", path+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT 'proofs/' || id FROM school_proof UNION ALL SELECT 'task-files/' || id FROM school_task_attachment")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		files = append(files, name)
	}
	return files, rows.Err()
}
