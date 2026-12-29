package integration_test

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestBackupWaitsForConcurrentRefresh(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"first", "second"} {
		p := filepath.Join(env.Home, name)
		clitest.Put(t, p, commandtest.Config("https://backup.example.invalid", "test-old-"+name))
		invoke(t, "y\n", "import", "--no-edit", p)
	}
	locked, release := make(chan struct{}), make(chan struct{})
	refreshResult := make(chan error, 1)
	go func() {
		refreshResult <- env.Store.InTransaction(func(tx storage.Transaction) error {
			close(locked)
			<-release
			all, err := tx.List()
			if err != nil {
				return err
			}
			var changes []storage.Change
			for _, item := range all {
				data, err := tx.Read(item)
				if err != nil {
					return err
				}
				data = bytes.Replace(data, []byte("test-old-"), []byte("test-new-"), 1)
				item.Digest = storage.Digest(data)
				changes = append(changes, storage.Change{Entry: item, Data: data})
			}
			return tx.Apply(changes)
		})
	}()
	select {
	case <-locked:
	case err := <-refreshResult:
		t.Fatalf("refresh could not lock: %v", err)
	}
	path := filepath.Join(env.Home, "working.tar.gz")
	snapshotResult := make(chan error, 1)
	go func() { snapshotResult <- backup.New().Create(env.Store, path) }()
	select {
	case err := <-snapshotResult:
		close(release)
		t.Fatalf("backup did not wait for the refresh lock: %v", err)
	case <-time.After(75 * time.Millisecond):
		close(release)
	}
	for _, err := range []error{<-refreshResult, <-snapshotResult} {
		if err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(env.Home, "restored")
	invoke(t, "y\n", "restore", "--to", root, path)
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		restored, err := tx.List()
		if err != nil {
			return err
		}
		if len(restored) != 2 {
			t.Fatal("backup missed refresh entries")
		}
		for _, entry := range restored {
			data, err := tx.Read(entry)
			if err != nil {
				return err
			}
			if !bytes.Contains(data, []byte("test-new-"+entry.Name)) {
				t.Fatal("backup returned a stale or mixed generation")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
