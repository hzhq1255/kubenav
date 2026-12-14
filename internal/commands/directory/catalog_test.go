package directory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/library"
)

const catalogConfig = `apiVersion: v1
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

func catalogFixture(t *testing.T) (library.Store, catalog.Entry) {
	t.Helper()
	store, err := library.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := catalog.Entry{
		ID: strings.Repeat("d", 32), Name: "alpha", Context: "ctx-a",
		Digest: library.Digest([]byte(catalogConfig)),
	}
	if err := store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: entry, Data: []byte(catalogConfig)}})
	}); err != nil {
		t.Fatal(err)
	}
	return store, entry
}

func TestCatalogShowsCurrentConfigWithoutAdopting(t *testing.T) {
	store, entry := catalogFixture(t)
	edited := strings.Replace(catalogConfig, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}

	items, err := New(store).Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ConfigProblem != nil || items[0].Namespace != "team-a" {
		t.Fatalf("catalog = %+v; want current namespace without problem", items)
	}
	if err := store.With(func(tx *library.Session) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if entries[0].Digest != entry.Digest {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("普通列表不应改写摘要: %v", err)
	}
}
