package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const backupConfig = `apiVersion: v1
kind: Config
current-context: ctx-a
clusters:
- name: c
  cluster: {server: https://a.example.invalid}
users:
- name: u
  user: {token: t}
contexts:
- name: ctx-a
  context: {cluster: c, user: u, namespace: default}
`

func TestBackupAdoptsExternalEdit(t *testing.T) {
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := model.Entry{
		ID: strings.Repeat("f", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest([]byte(backupConfig)),
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: []byte(backupConfig)}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(backupConfig, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(home, "backup.tar")
	if _, err := NewTransfer(home, store).Backup(archive); err != nil {
		t.Fatalf("backup err = %v; want adoption", err)
	}
	info, err := os.Stat(archive)
	if err != nil || info.Size() == 0 {
		t.Fatalf("backup file = %v, %v", info, err)
	}
}

type unavailableStore struct {
	storage.Store
	err error
}

type unreadableCatalog struct {
	storage.Transaction
	err error
}

func (tx unreadableCatalog) List() ([]model.Entry, error) { return nil, tx.err }

func (s unavailableStore) InTransaction(run func(storage.Transaction) error) error {
	return run(unreadableCatalog{err: s.err})
}

func (s unavailableStore) NewRestoreStage() (storage.RestoreStage, error) {
	return nil, s.err
}

func TestTransferStopsOnStorageFailure(t *testing.T) {
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("storage unavailable")
	transfer := NewTransfer(home, unavailableStore{Store: store, err: failure})
	path := filepath.Join(home, "backup.tar.gz")
	if _, err := transfer.Backup(path); !errors.Is(err, failure) {
		t.Fatalf("未返回目录读取错误: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("读取失败后仍发布了归档或无法检查目标: %v", err)
	}
	target, err := transfer.Restore(path, "", func(RestorePreview) error {
		t.Fatal("暂存区创建失败后不应询问确认")
		return nil
	})
	if !errors.Is(err, failure) || target != store.RootPath() {
		t.Fatalf("暂存失败应返回目标库和原错误: %q, %v", target, err)
	}
}
