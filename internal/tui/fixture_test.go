package tui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type sandbox struct {
	home, root, settingsPath string
	store                    storage.Store
}

func isolate(t *testing.T) sandbox {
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
	put(t, settingsPath, `{"language":"en"}`)
	return sandbox{home, root, settingsPath, store}
}

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func config(server, token string) string {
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

func entries(t *testing.T, store storage.Store) []model.Entry {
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

func unsetShellMarker(t *testing.T) {
	t.Helper()
	t.Setenv("KUBENAV_SESSION", "") // 测试结束时恢复宿主原值和存在位。
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
}

func withoutWhitespace(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
}

func awaitPathTest[T any](t *testing.T, events <-chan T) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for path input")
		var zero T
		return zero
	}
}

// 外部测试包注入真实 CLI，避免全屏生产包反向依赖命令入口。
var executeCLI func([]string, io.Reader, io.Writer, io.Writer) int

func SetCLIForTest(run func([]string, io.Reader, io.Writer, io.Writer) int) { executeCLI = run }

func invoke(t *testing.T, input string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if code := executeCLI(args, strings.NewReader(input), &out, &out); code != 0 {
		t.Fatalf("%v: exit=%d\n%s", args, code, out.String())
	}
	return out.String()
}
