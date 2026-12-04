package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVolunteerUpdateAcceptsMatchingLinuxProgram(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/usememos/memos/cmd/memos\n\ngo 1.27.4\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main(){println(\"26.12.0\")}\n"), 0600))
	binary := filepath.Join(dir, "program")
	command := exec.Command("go", "build", "-buildvcs=false", "-o", binary, ".")
	command.Dir = dir
	command.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	contents, err := os.ReadFile(binary)
	require.NoError(t, err)
	var data bytes.Buffer
	zipped := gzip.NewWriter(&data)
	archive := tar.NewWriter(zipped)
	require.NoError(t, archive.WriteHeader(&tar.Header{Name: "release/volunteer-linux-amd64", Typeflag: tar.TypeReg, Mode: 0755, Size: int64(len(contents))}))
	_, err = archive.Write(contents)
	require.NoError(t, err)
	require.NoError(t, archive.Close())
	require.NoError(t, zipped.Close())
	destination := filepath.Join(dir, "extracted")
	require.NoError(t, extractVolunteerUpdate(bytes.NewReader(data.Bytes()), destination, "amd64"))
	actual, err := os.ReadFile(destination)
	require.NoError(t, err)
	require.Equal(t, contents, actual)
}

func TestVolunteerUpdateRejectsUnsafeArchives(t *testing.T) {
	for _, test := range []struct {
		name string
		kind byte
	}{
		{"../volunteer-linux-amd64", tar.TypeReg},
		{"/volunteer-linux-amd64", tar.TypeReg},
		{"volunteer-linux-amd64", tar.TypeSymlink},
		{"volunteer-linux-arm64", tar.TypeReg},
		{"volunteer-linux-amd64", tar.TypeReg},
	} {
		t.Run(test.name+string(test.kind), func(t *testing.T) {
			var data bytes.Buffer
			zipped := gzip.NewWriter(&data)
			archive := tar.NewWriter(zipped)
			header := &tar.Header{Name: test.name, Mode: 0700, Typeflag: test.kind}
			if test.kind == tar.TypeReg {
				header.Size = 4
			}
			require.NoError(t, archive.WriteHeader(header))
			if test.kind == tar.TypeReg {
				_, err := archive.Write([]byte("fake"))
				require.NoError(t, err)
			}
			require.NoError(t, archive.Close())
			require.NoError(t, zipped.Close())
			require.Error(t, extractVolunteerUpdate(bytes.NewReader(data.Bytes()), filepath.Join(t.TempDir(), "candidate"), "amd64"))
		})
	}
}
