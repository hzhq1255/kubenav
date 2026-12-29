package environment

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const reconcileConfig = `apiVersion: v1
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

func reconcileFixture(t *testing.T) (storage.Store, model.Entry) {
	t.Helper()
	store, err := storage.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := model.Entry{
		ID: strings.Repeat("a", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest([]byte(reconcileConfig)),
		Probe: model.Probe{
			Time: time.Unix(1700000000, 0).UTC(), Status: kube.Available, Version: "v1.30.0", Outcome: model.ProbeFailed,
		},
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: []byte(reconcileConfig)}})
	}); err != nil {
		t.Fatal(err)
	}
	return store, entry
}

func TestReconcileAdoptsValidExternalEdit(t *testing.T) {
	store, entry := reconcileFixture(t)
	edited := strings.Replace(reconcileConfig, "namespace: default", "namespace: team-a", 1)
	edited = strings.Replace(edited, "token: t", "token: newer", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	var adopted model.Entry
	var namespace string
	var changed bool
	if err := store.InTransaction(func(tx storage.Transaction) error {
		updated, details, wasAdopted, err := Reconcile(tx, entry)
		adopted, namespace, changed = updated, details.Namespace, wasAdopted
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !changed || adopted.Digest != storage.Digest([]byte(edited)) || namespace != "team-a" {
		t.Fatalf("adopted=%v digest=%s namespace=%s", changed, adopted.Digest, namespace)
	}
	want := entry.Probe
	want.Outcome = model.ProbeUnknown
	if adopted.Probe != want {
		t.Fatalf("adopted history = %+v; want %+v", adopted.Probe, want)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		saved, err := Find(tx, entry.ID)
		if err == nil && saved.Probe != want {
			t.Errorf("saved history = %+v; want %+v", saved.Probe, want)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReconcilePreservesHistoryForMatchingDigest(t *testing.T) {
	store, entry := reconcileFixture(t)
	if err := store.InTransaction(func(tx storage.Transaction) error {
		got, _, changed, err := Reconcile(tx, entry)
		if changed || got.Probe != entry.Probe {
			t.Errorf("changed=%v history=%+v", changed, got.Probe)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

type cancelAfterRead struct {
	storage.Transaction
	cancel context.CancelFunc
}

func (tx cancelAfterRead) ReadCurrent(entry model.Entry) ([]byte, error) {
	data, err := tx.Transaction.ReadCurrent(entry)
	tx.cancel()
	return data, err
}

func TestReconcileCanceledBeforeAdoption(t *testing.T) {
	store, entry := reconcileFixture(t)
	if err := os.WriteFile(store.Path(entry.ID), []byte(reconcileConfig+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := store.InTransaction(func(tx storage.Transaction) error {
		_, _, adopted, err := ReconcileContext(ctx, cancelAfterRead{tx, cancel}, entry)
		if adopted || !errors.Is(err, context.Canceled) {
			t.Errorf("adopted=%v err=%v", adopted, err)
		}
		got, err := Find(tx, entry.ID)
		if got.Digest != entry.Digest || got.Probe != entry.Probe {
			t.Error("canceled adoption changed digest or history")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileRejectsBrokenConfig(t *testing.T) {
	store, entry := reconcileFixture(t)
	if err := os.WriteFile(store.Path(entry.ID), []byte("not-a-kubeconfig"), 0600); err != nil {
		t.Fatal(err)
	}
	err := store.InTransaction(func(tx storage.Transaction) error {
		_, _, _, err := Reconcile(tx, entry)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "no longer a valid kubeconfig") {
		t.Fatalf("err = %v; want invalid kubeconfig", err)
	}
}
