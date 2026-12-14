package managed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/library"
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

func reconcileFixture(t *testing.T) (library.Store, catalog.Entry) {
	t.Helper()
	store, err := library.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := catalog.Entry{
		ID: strings.Repeat("a", 32), Name: "alpha", Context: "ctx-a",
		Digest: library.Digest([]byte(reconcileConfig)),
	}
	if err := store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: entry, Data: []byte(reconcileConfig)}})
	}); err != nil {
		t.Fatal(err)
	}
	return store, entry
}

func TestReconcileAdoptsValidExternalEdit(t *testing.T) {
	store, entry := reconcileFixture(t)
	edited := strings.Replace(reconcileConfig, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	var adopted catalog.Entry
	var namespace string
	var changed bool
	if err := store.With(func(tx *library.Session) error {
		updated, details, wasAdopted, err := Reconcile(tx, entry)
		adopted, namespace, changed = updated, details.Namespace, wasAdopted
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !changed || adopted.Digest != library.Digest([]byte(edited)) || namespace != "team-a" {
		t.Fatalf("adopted=%v digest=%s namespace=%s", changed, adopted.Digest, namespace)
	}
}

func TestReconcileRejectsBrokenConfig(t *testing.T) {
	store, entry := reconcileFixture(t)
	if err := os.WriteFile(store.Path(entry.ID), []byte("not-a-kubeconfig"), 0600); err != nil {
		t.Fatal(err)
	}
	err := store.With(func(tx *library.Session) error {
		_, _, _, err := Reconcile(tx, entry)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "no longer a valid kubeconfig") {
		t.Fatalf("err = %v; want invalid kubeconfig", err)
	}
}
