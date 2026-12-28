package transfer

import (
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
	if err := store.With(func(tx *storage.Session) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: []byte(backupConfig)}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(backupConfig, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(home, "backup.tar")
	if _, err := New(home, store).Backup(archive); err != nil {
		t.Fatalf("backup err = %v; want adoption", err)
	}
	info, err := os.Stat(archive)
	if err != nil || info.Size() == 0 {
		t.Fatalf("backup file = %v, %v", info, err)
	}
}
