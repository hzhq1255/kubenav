// Package commandtest 为命令及工作流测试准备独立的配置与受管库。
package commandtest

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
)

type Sandbox struct {
	Home, Root, SettingsPath string
	Store                    storage.Store
}

func Isolate(t *testing.T) Sandbox {
	t.Helper()
	home := t.TempDir()
	root := filepath.Join(home, "library")
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("KUBENAV_HOME", root)
	t.Setenv("KSWITCH_HOME", "")
	t.Setenv("KUBECONFIG", "")
	settingsPath := filepath.Join(home, ".config", "kswitch", storage.SettingsFilename)
	clitest.Put(t, settingsPath, `{"language":"en"}`)
	return Sandbox{home, root, settingsPath, store}
}

func Entries(t *testing.T, store storage.Store) []model.Entry {
	t.Helper()
	var result []model.Entry
	if err := store.InTransaction(func(tx storage.Transaction) error {
		var err error
		result, err = tx.List()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return result
}

func Config(server, token string) string {
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: shared
clusters:
- name: cluster
  cluster: {server: %q}
users:
- name: operator
  user: {token: %q}
contexts:
- name: shared
  context: {cluster: cluster, user: operator, namespace: team}
`, server, token)
}
