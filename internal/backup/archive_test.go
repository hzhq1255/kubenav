package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

// 在清点文件与写归档之间模拟另一个写入方，不依赖调度时序。
type changingSnapshot struct {
	storage.SnapshotReader
	afterInventory func() error
}

func (s changingSnapshot) SnapshotInventory() ([]storage.SnapshotEntry, error) {
	items, err := s.SnapshotReader.SnapshotInventory()
	if err != nil {
		return nil, err
	}
	return items, s.afterInventory()
}

const devConfig = `apiVersion: v1
kind: Config
current-context: dev
contexts:
- name: dev
  context: {cluster: dev}
clusters:
- name: dev
  cluster: {server: https://dev.invalid}
`

func TestBackupDoesNotPublishOnConflict(t *testing.T) {
	root := t.TempDir()
	store, err := storage.New(filepath.Join(root, "source"))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte(devConfig)
	entry := model.Entry{ID: strings.Repeat("1", 32), Name: "dev", Context: "dev", Digest: storage.Digest(data)}
	if err := store.InTransaction(func(tx storage.Transaction) error { return tx.Apply([]storage.Change{{Entry: entry, Data: data}}) }); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "backup.tgz")
	path := store.Path(entry.ID)
	if err := store.WithSnapshot(func(reader storage.SnapshotReader) error {
		archive := New()
		write := func(change func() error) error {
			return archive.Create(lockedSource{changingSnapshot{reader, change}}, output)
		}
		err := write(func() error { return os.WriteFile(path, append(data, []byte("# edited")...), 0600) })
		if err == nil || !strings.Contains(err.Error(), "digest mismatch") {
			t.Fatalf("published inconsistent source: %v", err)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatal("partial backup published")
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			return err
		}
		err = write(func() error { return os.WriteFile(output, []byte("other writer"), 0600) })
		if !errors.Is(err, os.ErrExist) {
			t.Fatalf("late output conflict: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "other writer" {
		t.Fatal("overwrote concurrent backup")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := New().Create(store, filepath.Join(root, "incomplete.tgz")); err == nil {
		t.Fatal("archived missing credential")
	}
	if files, err := filepath.Glob(filepath.Join(root, ".kswitch-backup-*")); err != nil || len(files) > 0 {
		t.Fatal("backup staging directory leaked")
	}
}

func TestArchiveSnapshotFormats(t *testing.T) {
	for _, tc := range []struct {
		name     string
		version  int
		outcomes []model.ProbeOutcome
	}{
		{"migration", 1, []model.ProbeOutcome{model.ProbeUnknown}},
		{"default", 2, []model.ProbeOutcome{model.ProbeUnknown, model.ProbeFailed, model.ProbePassed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			source, err := storage.New(filepath.Join(dir, "source"))
			if err != nil {
				t.Fatal(err)
			}
			target, err := storage.New(filepath.Join(dir, "target"))
			if err != nil {
				t.Fatal(err)
			}
			var changes []storage.Change
			for i, outcome := range tc.outcomes {
				id := strings.Repeat("abc"[i:i+1], 32)
				data := []byte(devConfig + "# " + id + "\n")
				entry := model.Entry{
					ID: id, Name: id, Context: "dev", Digest: storage.Digest(data),
					Probe: model.Probe{Time: time.Unix(1700000000, 0).UTC(), Status: "available", Version: "v1.30.0", Outcome: outcome},
				}
				changes = append(changes, storage.Change{Entry: entry, Data: data})
			}
			if err := source.WithCopies(func(tx storage.Copies) error {
				if err := tx.Apply(changes); err != nil {
					return err
				}
				if tc.version == 2 {
					_, err := tx.CreateCopy("run", changes[0].Entry.ID, changes[0].Data)
					return err
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "backup.tgz")
			if tc.version == 1 {
				verify, err := target.NewRestoreStage()
				if err != nil {
					t.Fatal(err)
				}
				defer verify.Close()
				if err := source.WithSnapshot(func(reader storage.SnapshotReader) error {
					return MigrationBackup(reader, verify, path)
				}); err != nil {
					t.Fatal(err)
				}
			} else if err := New().Create(source, path); err != nil {
				t.Fatal(err)
			}

			bad := swapManifestVersion(t, path, tc.version)
			rejected, err := target.NewRestoreStage()
			if err != nil {
				t.Fatal(err)
			}
			defer rejected.Close()
			if _, err := New().PrepareRestore(bad, rejected); err == nil || !strings.Contains(err.Error(), "invalid SQLite snapshot") {
				t.Fatalf("清单与快照版本错配未在读库时拒绝: %v", err)
			}
			if rejected.Install() == nil {
				t.Fatal("错配归档可发布")
			}
			if _, err := os.Stat(target.Root); !os.IsNotExist(err) {
				t.Fatal("错配归档改变了目标库")
			}

			stage, err := target.NewRestoreStage()
			if err != nil {
				t.Fatal(err)
			}
			defer stage.Close()
			preview, err := New().PrepareRestore(path, stage)
			if err != nil || preview.Count != len(changes) {
				t.Fatalf("恢复预览: %+v, %v", preview, err)
			}
			if err := stage.Install(); err != nil {
				t.Fatal(err)
			}
			if err := target.InTransaction(func(tx storage.Transaction) error {
				entries, err := tx.List()
				if err != nil || len(entries) != len(changes) {
					t.Fatalf("恢复条目数: %d, %v", len(entries), err)
				}
				for i, e := range entries {
					want := changes[i]
					if e.ID != want.Entry.ID || e.Probe != want.Entry.Probe || e.Digest != want.Entry.Digest {
						t.Fatalf("条目 %d 的 ID、探测历史或摘要变化", i)
					}
					if data, err := tx.Read(e); err != nil || !bytes.Equal(data, want.Data) {
						t.Fatalf("受管文件变化: %v", err)
					}
					if n, err := tx.CopyReferences(e.ID); err != nil || n != 0 {
						t.Fatalf("恢复后存在会话引用: %d, %v", n, err)
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// 只改清单中的一个数字，保留原始数据库、成员摘要和 tar 头。
func swapManifestVersion(t *testing.T, path string, want int) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(bytes.NewReader(raw))
	if h, err := r.Next(); err != nil || h.Name != "manifest.json" {
		t.Fatalf("归档首成员: %v, %v", h, err)
	}
	var m manifest
	if err := json.NewDecoder(r).Decode(&m); err != nil || m.Version != want {
		t.Fatalf("归档版本: got %d, want %d, %v", m.Version, want, err)
	}
	from, to := []byte(`"version":1`), []byte(`"version":2`)
	if want == 2 {
		from, to = to, from
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(bytes.Replace(raw, from, to, 1)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	bad := path + ".mismatch"
	if err := os.WriteFile(bad, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return bad
}

func TestMigrationBackupRequiresSuccessfulReadback(t *testing.T) {
	dir := t.TempDir()
	source, err := storage.New(filepath.Join(dir, "source"))
	if err != nil {
		t.Fatal(err)
	}
	stage, err := source.NewRestoreStage()
	if err != nil {
		t.Fatal(err)
	}
	defer stage.Close()
	// 写归档可以成功，回读时禁止覆盖已有暂存文件。
	if err := os.WriteFile(stage.SnapshotPath(), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	err = source.WithSnapshot(func(reader storage.SnapshotReader) error {
		return MigrationBackup(reader, stage, filepath.Join(dir, "migration.tgz"))
	})
	if !errors.Is(err, os.ErrExist) || stage.Install() == nil {
		t.Fatalf("未拒绝迁前备份回读失败: %v", err)
	}
	if data, err := os.ReadFile(stage.SnapshotPath()); err != nil || string(data) != "keep" {
		t.Fatal("回读覆盖了暂存文件")
	}
}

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
