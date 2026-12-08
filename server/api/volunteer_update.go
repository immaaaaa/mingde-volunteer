package api

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"debug/buildinfo"
	"debug/elf"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pkg/errors"

	school "github.com/usememos/memos/store/volunteer"
)

func extractVolunteerUpdate(reader io.Reader, destination, arch string) error {
	zipped, err := gzip.NewReader(reader)
	if err != nil {
		return school.InvalidInput("更新包必须是有效的 tar.gz 文件")
	}
	defer zipped.Close()
	expanded := &io.LimitedReader{R: zipped, N: 512 << 20}
	archive := tar.NewReader(expanded)
	found := false
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.Wrap(err, "read update archive")
		}
		clean := path.Clean(header.Name)
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "\\") {
			return school.InvalidInput("更新包包含非法路径")
		}
		if header.Typeflag == tar.TypeDir {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return school.InvalidInput("更新包不允许包含链接或设备文件")
		}
		if path.Base(clean) != "volunteer-linux-"+arch {
			continue
		}
		if found || header.Size < 1 || header.Size > 256<<20 {
			return school.InvalidInput("更新包中的程序无效或重复")
		}
		file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(file, archive)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		found = true
	}
	if _, err := io.Copy(io.Discard, expanded); err != nil {
		return school.InvalidInput("更新包校验失败")
	}
	if expanded.N == 0 {
		return school.InvalidInput("更新包解压后过大")
	}
	if !found {
		return school.InvalidInput("更新包与服务器架构不符")
	}
	binary, err := elf.Open(destination)
	if err != nil {
		return school.InvalidInput("更新包不包含有效 Linux 程序")
	}
	defer binary.Close()
	expected := elf.EM_X86_64
	if arch == "arm64" {
		expected = elf.EM_AARCH64
	}
	if binary.Machine != expected {
		return school.InvalidInput("更新程序架构与服务器不符")
	}
	info, err := buildinfo.ReadFile(destination)
	if err != nil || info.Path != "github.com/usememos/memos/cmd/memos" {
		return school.InvalidInput("更新包不是本系统的程序")
	}
	return nil
}

func volunteerUpdateSupport() (bool, string) {
	if runtime.GOOS != "linux" {
		return false, "当前服务运行于 " + runtime.GOOS + "，不支持网页自动更新。请下载对应系统的安装包，停止程序后手动替换。"
	}
	if os.Getenv("INVOCATION_ID") == "" {
		return false, "当前服务未由 systemd 管理，不支持网页自动重启，请按部署说明手动更新。"
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return false, "当前服务器架构不支持网页自动更新。"
	}
	return true, ""
}

func (s *volunteerService) updateAvailability(w http.ResponseWriter, r *http.Request) {
	actor, err := s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if actor.Role != "admin" {
		httpFailure(w, school.ErrForbidden)
		return
	}
	supported, reason := volunteerUpdateSupport()
	writeVolunteerJSON(w, map[string]any{"supported": supported, "reason": reason, "platform": runtime.GOOS, "architecture": runtime.GOARCH})
}

func (s *volunteerService) installUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.takeBackupOperation(w) {
		return
	}
	defer s.backupOp.Unlock()
	s.dataMu.RLock()
	actor, err := s.httpActor(r)
	s.dataMu.RUnlock()
	if err != nil {
		httpFailure(w, err)
		return
	}
	if actor.Role != "admin" {
		httpFailure(w, school.ErrForbidden)
		return
	}
	if supported, reason := volunteerUpdateSupport(); !supported {
		httpFailure(w, school.InvalidInput(reason))
		return
	}
	if !s.updateMu.TryLock() {
		httpFailure(w, school.InvalidInput("已有更新正在安装"))
		return
	}
	installed := false
	defer func() {
		if !installed {
			s.updateMu.Unlock()
		}
	}()
	executable, err := os.Executable()
	if err != nil {
		httpFailure(w, err)
		return
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		httpFailure(w, err)
		return
	}
	staging, err := os.MkdirTemp(filepath.Dir(executable), ".volunteer-update-")
	if err != nil {
		httpFailure(w, school.InvalidInput("程序目录不可写，请按部署说明启用自动更新权限"))
		return
	}
	defer os.RemoveAll(staging)
	r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
	candidate := filepath.Join(staging, "volunteer")
	if err := extractVolunteerUpdate(r.Body, candidate, runtime.GOARCH); err != nil {
		httpFailure(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, candidate, "--version").Output()
	if err != nil || len(output) == 0 || len(output) > 200 {
		httpFailure(w, school.InvalidInput("更新程序版本检查失败"))
		return
	}
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	actor, err = s.httpActor(r)
	if err != nil {
		httpFailure(w, err)
		return
	}
	if actor.Role != "admin" {
		httpFailure(w, school.ErrForbidden)
		return
	}
	backupCtx, backupCancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer backupCancel()
	_, err = s.backups.Create(backupCtx, "pre-update")
	s.recordBackupResult("pre-update", err)
	if err != nil {
		httpFailure(w, err)
		return
	}
	backup := executable + ".previous"
	if err := os.Rename(executable, backup); err != nil {
		httpFailure(w, err)
		return
	}
	if err := os.Rename(candidate, executable); err != nil {
		if rollbackErr := os.Rename(backup, executable); rollbackErr != nil {
			httpFailure(w, errors.Wrap(rollbackErr, "restore previous executable"))
			return
		}
		httpFailure(w, err)
		return
	}
	installed = true
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"installed":true,"restarting":true}`))
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	time.AfterFunc(time.Second, func() {
		process, err := os.FindProcess(os.Getpid())
		if err == nil {
			_ = process.Signal(os.Interrupt)
		}
	})
}
