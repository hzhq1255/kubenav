package activation_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestConcurrentDefaultSwitch(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "")
	entries := []model.Entry{}
	for _, name := range []string{"a", "b"} {
		entry := model.Entry{ID: strings.Repeat(name, 32), Name: name, Context: "sample", Digest: storage.Digest(data)}
		applyManaged(t, store, entry, data)
		entries = append(entries, entry)
	}
	start := make(chan struct{})
	done := make(chan error, len(entries))
	for _, entry := range entries {
		go func() {
			<-start
			_, err := activation.New(home, store).SwitchDefault(activation.SwitchTarget{ID: entry.ID})
			done <- err
		}()
	}
	close(start)
	for range entries {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	target, err := os.Readlink(filepath.Join(home, ".kube", "config"))
	if err != nil || (target != store.Path(entries[0].ID) && target != store.Path(entries[1].ID)) {
		t.Fatalf("unexpected default %q: %v", target, err)
	}
	for _, entry := range entries {
		got, err := os.ReadFile(store.Path(entry.ID))
		if err != nil || storage.Digest(got) != entry.Digest {
			t.Fatalf("config changed: %v", err)
		}
	}
}

func TestPrepareSwitchAdoptsExternalEdit(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "default")
	entry := model.Entry{ID: strings.Repeat("6", 32), Name: "alpha", Context: "sample", Digest: storage.Digest(data)}
	applyManaged(t, store, entry, data)
	edited := namespaceConfig("https://cluster.example.invalid", "team-a")
	if err := os.WriteFile(store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	environment := activation.New(home, store)
	adopted, err := environment.PrepareSwitch(activation.SwitchTarget{ID: entry.ID})
	if err != nil || !adopted {
		t.Fatalf("prepare = %v, %v; want adoption", adopted, err)
	}
	adopted, err = environment.PrepareSwitch(activation.SwitchTarget{ID: entry.ID})
	if err != nil || adopted {
		t.Fatalf("second prepare = %v, %v; want no adoption", adopted, err)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if entries[0].Digest != storage.Digest(edited) {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("摘要未接管: %v", err)
	}
}
