package volunteerbackup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/errors"

	school "github.com/usememos/memos/store/volunteer"
)

// MaxArchiveBytes bounds uploaded/completed backup archives to one GiB.
const MaxArchiveBytes int64 = 1 << 30
const maxExpandedBytes int64 = 2 << 30
const databaseName = "database.sqlite3"

type digest struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type manifest struct {
	Format             int                       `json:"format"`
	CreatedAt          string                    `json:"createdAt"`
	ApplicationVersion string                    `json:"applicationVersion"`
	Reason             string                    `json:"reason"`
	Database           school.BackupDatabaseInfo `json:"database"`
	Files              map[string]digest         `json:"files"`
}

// Preview is returned only after every archive member and the database are checked.
type Preview struct {
	Entry    Entry `json:"entry"`
	Uploaded bool  `json:"uploaded"`
}

func validMember(name string) bool {
	if name == databaseName {
		return true
	}
	parts := strings.Split(name, "/")
	return len(parts) == 2 && (parts[0] == "proofs" || parts[0] == "task-files") && validID(parts[1])
}

// Create snapshots the database and all referenced files while the caller blocks writes.
func (m *Manager) Create(ctx context.Context, reason string) (Entry, error) {
	entry := Entry{}
	if reason != "manual" && reason != "automatic" && reason != "pre-update" && reason != "pre-restore" {
		return entry, school.ErrInvalid
	}
	work, err := os.MkdirTemp(m.root, ".snapshot-")
	if err != nil {
		return entry, err
	}
	defer os.RemoveAll(work)
	database := filepath.Join(work, databaseName)
	if err := m.db.BackupDatabase(ctx, database); err != nil {
		return entry, err
	}
	info, err := m.db.InspectBackupDatabase(ctx, database)
	if err != nil {
		return entry, err
	}
	refs, err := m.db.BackupFileReferences(ctx, database)
	if err != nil {
		return entry, err
	}
	if len(refs) > 20000 {
		return entry, school.InvalidInput("备份文件数量超过上限")
	}
	document := manifest{Format: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Reason: reason, ApplicationVersion: m.version, Database: info, Files: map[string]digest{}}
	temp, err := os.CreateTemp(m.root, ".archive-")
	if err != nil {
		return entry, err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	archiveHash := sha256.New()
	writer := zip.NewWriter(io.MultiWriter(temp, archiveHash))
	closed := false
	defer func() {
		if !closed {
			_ = writer.Close()
		}
	}()
	total := int64(0)
	for _, name := range append([]string{databaseName}, refs...) {
		if !validMember(name) {
			return entry, school.InvalidInput("数据中包含无效的附件路径")
		}
		source := filepath.Join(m.data, filepath.FromSlash(name))
		if name == databaseName {
			source = database
		}
		if name != databaseName {
			parent, err := os.Lstat(filepath.Dir(source))
			if err != nil {
				return entry, err
			}
			if parent.Mode()&os.ModeSymlink != 0 {
				return entry, school.InvalidInput("附件目录不允许使用符号链接")
			}
		}
		stat, err := os.Lstat(source)
		if err != nil {
			return entry, errors.Wrap(err, "read referenced backup file")
		}
		if !stat.Mode().IsRegular() {
			return entry, school.InvalidInput("附件必须是普通文件")
		}
		total += stat.Size()
		if total > maxExpandedBytes {
			return entry, school.InvalidInput("备份数据超过 2 GB 上限")
		}
		file, err := os.Open(source)
		if err != nil {
			return entry, err
		}
		part, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			_ = file.Close()
			return entry, err
		}
		hash := sha256.New()
		size, copyErr := io.Copy(io.MultiWriter(part, hash), contextReader{ctx, file})
		closeErr := file.Close()
		if copyErr != nil {
			return entry, copyErr
		}
		if closeErr != nil {
			return entry, closeErr
		}
		if size != stat.Size() {
			return entry, errors.New("backup file changed during snapshot")
		}
		document.Files[name] = digest{Bytes: size, SHA256: hex.EncodeToString(hash.Sum(nil))}
	}
	bytes, err := json.Marshal(document)
	if err != nil {
		return entry, err
	}
	part, err := writer.Create("manifest.json")
	if err != nil {
		return entry, err
	}
	if _, err := part.Write(bytes); err != nil {
		return entry, err
	}
	if err := writer.Close(); err != nil {
		return entry, err
	}
	closed = true
	if err := temp.Sync(); err != nil {
		return entry, err
	}
	stat, err := temp.Stat()
	if err != nil {
		return entry, err
	}
	if stat.Size() > MaxArchiveBytes {
		return entry, school.InvalidInput("压缩后的备份超过 1 GB 上限")
	}
	if err := temp.Close(); err != nil {
		return entry, err
	}
	entry = Entry{ID: newID(), CreatedAt: document.CreatedAt, Reason: reason, ApplicationVersion: m.version, Bytes: stat.Size(), SHA256: hex.EncodeToString(archiveHash.Sum(nil)), Database: info}
	destination, _ := m.ArchivePath(entry.ID)
	if err := os.Rename(temp.Name(), destination); err != nil {
		return entry, err
	}
	if err := writeJSON(filepath.Join(m.root, entry.ID+".json"), entry); err != nil {
		_ = os.Remove(destination)
		return entry, err
	}
	if err := m.retainAutomatic(); err != nil {
		return entry, err
	}
	return entry, nil
}

// Import validates an uploaded archive before retaining it for a later confirmed restore.
func (m *Manager) Import(ctx context.Context, reader io.Reader) (Preview, error) {
	result := Preview{Uploaded: true}
	temp, err := os.CreateTemp(filepath.Join(m.root, "imports"), ".upload-")
	if err != nil {
		return result, err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	size, err := io.Copy(temp, io.LimitReader(contextReader{ctx, reader}, MaxArchiveBytes+1))
	if err != nil {
		return result, err
	}
	if size > MaxArchiveBytes {
		return result, school.InvalidInput("备份包不能超过 1 GB")
	}
	if err := temp.Close(); err != nil {
		return result, err
	}
	document, stage, err := m.load(ctx, temp.Name())
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(stage)
	hash, err := fileHash(ctx, temp.Name())
	if err != nil {
		return result, err
	}
	id := newID()
	destination := filepath.Join(m.root, "imports", id+".zip")
	if err := os.Rename(temp.Name(), destination); err != nil {
		return result, err
	}
	result.Entry = Entry{ID: id, CreatedAt: document.CreatedAt, Reason: "uploaded", ApplicationVersion: document.ApplicationVersion, Bytes: size, SHA256: hash, Database: document.Database}
	return result, nil
}

// Inspect checks a selected server archive or previously uploaded archive again.
func (m *Manager) Inspect(ctx context.Context, id string, uploaded bool) (Preview, error) {
	result := Preview{Uploaded: uploaded}
	path, err := m.selectedPath(id, uploaded)
	if err != nil {
		return result, err
	}
	document, stage, err := m.load(ctx, path)
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(stage)
	stat, err := os.Stat(path)
	if err != nil {
		return result, err
	}
	hash, err := fileHash(ctx, path)
	if err != nil {
		return result, err
	}
	result.Entry = Entry{ID: id, CreatedAt: document.CreatedAt, Reason: document.Reason, ApplicationVersion: document.ApplicationVersion, Bytes: stat.Size(), SHA256: hash, Database: document.Database}
	return result, nil
}

func (m *Manager) selectedPath(id string, uploaded bool) (string, error) {
	path, err := m.ArchivePath(id)
	if err != nil {
		return "", err
	}
	if uploaded {
		path = filepath.Join(m.root, "imports", id+".zip")
	}
	return path, nil
}

func fileHash(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, contextReader{ctx, file}); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *Manager) load(ctx context.Context, path string) (manifest, string, error) {
	document := manifest{}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return document, "", school.InvalidInput("请选择本系统生成的有效 ZIP 备份包")
	}
	defer archive.Close()
	if len(archive.File) > 20002 {
		return document, "", school.InvalidInput("备份包文件数量超过上限")
	}
	stage, err := os.MkdirTemp(m.root, ".restore-")
	if err != nil {
		return document, "", err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(stage)
		}
	}()
	found := map[string]digest{}
	seen := map[string]bool{}
	total := int64(0)
	for _, part := range archive.File {
		if seen[part.Name] || (!validMember(part.Name) && part.Name != "manifest.json") || !part.Mode().IsRegular() {
			return document, "", school.InvalidInput("备份包包含重复、非法路径或链接")
		}
		seen[part.Name] = true
		if part.UncompressedSize64 > uint64(maxExpandedBytes) {
			return document, "", school.InvalidInput("备份包解压后过大")
		}
		total += int64(part.UncompressedSize64)
		if total > maxExpandedBytes {
			return document, "", school.InvalidInput("备份包解压后超过 2 GB")
		}
		reader, err := part.Open()
		if err != nil {
			return document, "", err
		}
		if part.Name == "manifest.json" {
			bytes, readErr := io.ReadAll(io.LimitReader(contextReader{ctx, reader}, 1<<20))
			closeErr := reader.Close()
			if readErr != nil {
				return document, "", readErr
			}
			if closeErr != nil {
				return document, "", closeErr
			}
			if len(bytes) == 1<<20 {
				return document, "", school.InvalidInput("备份清单过大")
			}
			if err := json.Unmarshal(bytes, &document); err != nil {
				return document, "", school.InvalidInput("备份清单无效")
			}
			continue
		}
		destination := filepath.Join(stage, filepath.FromSlash(part.Name))
		if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			_ = reader.Close()
			return document, "", err
		}
		file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			_ = reader.Close()
			return document, "", err
		}
		hash := sha256.New()
		size, copyErr := io.Copy(io.MultiWriter(file, hash), contextReader{ctx, io.LimitReader(reader, maxExpandedBytes+1)})
		closeErr := file.Close()
		readCloseErr := reader.Close()
		if copyErr != nil {
			return document, "", copyErr
		}
		if closeErr != nil {
			return document, "", closeErr
		}
		if readCloseErr != nil {
			return document, "", readCloseErr
		}
		if size != int64(part.UncompressedSize64) {
			return document, "", school.InvalidInput("备份文件大小校验失败")
		}
		found[part.Name] = digest{Bytes: size, SHA256: hex.EncodeToString(hash.Sum(nil))}
	}
	if document.Format != 1 || !seen["manifest.json"] || !seen[databaseName] || len(document.Files) != len(found) {
		return document, "", school.InvalidInput("备份格式不兼容或文件缺失")
	}
	if _, err := time.Parse(time.RFC3339Nano, document.CreatedAt); err != nil {
		return document, "", school.InvalidInput("备份时间无效")
	}
	for name, actual := range found {
		if document.Files[name] != actual {
			return document, "", school.InvalidInput("备份文件校验失败，文件可能已损坏")
		}
	}
	info, err := m.db.InspectBackupDatabase(ctx, filepath.Join(stage, databaseName))
	if err != nil {
		return document, "", err
	}
	if info != document.Database {
		return document, "", school.InvalidInput("备份清单与数据库内容不一致")
	}
	refs, err := m.db.BackupFileReferences(ctx, filepath.Join(stage, databaseName))
	if err != nil {
		return document, "", err
	}
	if len(refs)+1 != len(found) {
		return document, "", school.InvalidInput("备份附件清单不完整")
	}
	for _, name := range refs {
		if _, ok := found[name]; !ok {
			return document, "", school.InvalidInput("备份缺少活动附件")
		}
	}
	for _, name := range []string{"proofs", "task-files"} {
		if err := os.MkdirAll(filepath.Join(stage, name), 0700); err != nil {
			return document, "", err
		}
	}
	complete = true
	return document, stage, nil
}

// CleanupImports discards unused uploaded packages after one hour.
func (m *Manager) CleanupImports(now time.Time) error {
	root := filepath.Join(m.root, "imports")
	files, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		stat, err := file.Info()
		if err != nil {
			return err
		}
		if now.Sub(stat.ModTime()) > time.Hour {
			if err := os.Remove(filepath.Join(root, file.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
