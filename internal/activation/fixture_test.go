package activation_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

// managedNamespaceFixture 写入并切换到单个受管条目，返回其生效配置所在的 HOME。
func managedNamespaceFixture(t *testing.T, data []byte, id string) (string, storage.Store) {
	t.Helper()
	home, store := namespaceFixture(t)
	entry := model.Entry{
		ID: strings.Repeat(id, 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	if _, err := activation.New(home, store).SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	return home, store
}

func namespaceFixture(t *testing.T) (string, storage.Store) {
	t.Helper()
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	return home, store
}

func applyManaged(t *testing.T, store storage.Store, entry model.Entry, data []byte) {
	t.Helper()
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: data}})
	}); err != nil {
		t.Fatal(err)
	}
}

func namespaceConfig(server, namespace string) []byte {
	context := "cluster: sample"
	if namespace != "" {
		context += ", namespace: " + namespace
	}
	return []byte(fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: sample
clusters:
- name: sample
  cluster: {server: %s}
contexts:
- name: sample
  context: {%s}
`, server, context))
}
