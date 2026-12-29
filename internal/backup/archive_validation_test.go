package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestUnsafeRestoreMembersAreRejectedBeforePreview(t *testing.T) {
	for _, tc := range []struct {
		name     string
		record   record
		member   string
		typeflag byte
		mode     os.FileMode
		want     string
	}{
		{"traversal", record{"../escape", 3, storage.Digest([]byte("abc"))}, "../escape", tar.TypeReg, 0600, "invalid path"},
		{"symlink", record{database, 3, storage.Digest([]byte("abc"))}, database, tar.TypeSymlink, 0600, "invalid member"},
		{"mismatch", record{database, 3, storage.Digest([]byte("def"))}, database, tar.TypeReg, 0600, "checksum mismatch"},
		{"invalid database", record{database, 3, storage.Digest([]byte("abc"))}, database, tar.TypeReg, 0600, "invalid SQLite snapshot"},
		{"public archive", record{database, 3, storage.Digest([]byte("abc"))}, database, tar.TypeReg, 0644, "regular private file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var output bytes.Buffer
			z := gzip.NewWriter(&output)
			w := tar.NewWriter(z)
			m, err := json.Marshal(manifest{Version: version, Files: []record{tc.record}})
			if err != nil {
				t.Fatal(err)
			}
			if err := tarFile(w, manifestName, int64(len(m)), bytes.NewReader(m)); err != nil {
				t.Fatal(err)
			}
			if tc.typeflag == tar.TypeReg {
				if err := tarFile(w, tc.member, 3, strings.NewReader("abc")); err != nil {
					t.Fatal(err)
				}
			} else if err := w.WriteHeader(&tar.Header{Name: tc.member, Mode: 0600, Typeflag: tc.typeflag, Linkname: "../escape"}); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(dir, "archive.tar.gz")
			if err := os.WriteFile(input, output.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(input, tc.mode); err != nil {
				t.Fatal(err)
			}
			target, err := storage.New(filepath.Join(dir, "target"))
			if err != nil {
				t.Fatal(err)
			}
			stage, err := target.NewRestoreStage()
			if err != nil {
				t.Fatal(err)
			}
			preview, err := New().PrepareRestore(input, stage)
			stage.Close()
			if err == nil || !strings.Contains(err.Error(), tc.want) || preview.Dependencies != nil {
				t.Fatalf("restore result: %v, preview: %+v", err, preview)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "archive.tar.gz" {
				t.Fatalf("invalid archive left files: %v %v", files, err)
			}
		})
	}
}

func TestRestoreRejectsInconsistentArchive(t *testing.T) {
	db := record{database, 3, storage.Digest([]byte("abc"))}
	for _, tc := range []struct {
		name, problem string
	}{
		{"version", "unsupported backup"},
		{"unknown field", "invalid backup manifest"},
		{"manifest order", "invalid backup manifest"},
		{"duplicate record", "duplicate paths"},
		{"oversize", "invalid file size"},
		{"no database", "no SQLite snapshot"},
		{"missing member", "missing files"},
		{"duplicate member", "duplicated"},
		{"wrong length", "wrong size"},
		{"truncated gzip", "gzip checksum"},
		{"appended stream", "trailing data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := manifest{Version: version, Files: []record{db}}
			switch tc.name {
			case "version":
				m.Version++
			case "duplicate record":
				m.Files = append(m.Files, db)
			case "oversize":
				m.Files[0].Size = maxContents + 1
			case "no database":
				m.Files = nil
			case "wrong length":
				m.Files[0].Size++
			}
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "unknown field" {
				raw = append(raw[:len(raw)-1], []byte(`,"unexpected":true}`)...)
			}
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			w := tar.NewWriter(gz)
			add := func(name string, data []byte) {
				if err := tarFile(w, name, int64(len(data)), bytes.NewReader(data)); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "manifest order" {
				add(database, []byte("abc"))
			}
			add(manifestName, raw)
			if tc.name != "missing member" {
				add(database, []byte("abc"))
			}
			if tc.name == "duplicate member" {
				add(database, []byte("abc"))
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			data := buf.Bytes()
			switch tc.name {
			case "truncated gzip":
				data = data[:len(data)-4]
			case "appended stream":
				data = append(data, data...)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "bad.tgz")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			target, err := storage.New(filepath.Join(dir, "target"))
			if err != nil {
				t.Fatal(err)
			}
			stage, err := target.NewRestoreStage()
			if err != nil {
				t.Fatal(err)
			}
			defer stage.Close()
			if _, err := New().PrepareRestore(path, stage); err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Fatalf("want %s, got %v", tc.problem, err)
			}
			if err := stage.Install(); err == nil {
				t.Fatal("published corrupt archive")
			}
			if _, err := os.Stat(target.Root); !os.IsNotExist(err) {
				t.Fatal("destination changed")
			}
		})
	}
}
