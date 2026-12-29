package commands

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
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

func attempt(input string, args ...string) (string, error) {
	var output bytes.Buffer
	err := run(args, strings.NewReader(input), &output, &output)
	return output.String(), err
}

func invoke(t *testing.T, input string, args ...string) string {
	t.Helper()
	output, err := attempt(input, args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, output)
	}
	return output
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

func TestImportCancelledAndInvalidSources(t *testing.T) {
	env := isolate(t)
	for _, input := range []string{"", "q\n", "unknown\n", "local\n", "local\n\n", "ssh\nexample.invalid\n/cancel\n", "legacy\n"} {
		if out, err := attempt(input, "import"); err == nil || strings.Contains(out, "Saved") {
			t.Fatalf("unexpected import: %q", out)
		}
	}
	path := filepath.Join(env.home, "invalid.yaml")
	for _, user := range []string{`{client-certificate: missing}`, `{client-key: missing}`, `{client-key-data: YWJj}`, `{exec: {command: ""}}`, `{client-key: key, client-key-data: YWJj}`} {
		put(t, path, strings.Replace(config("https://invalid.example", "private"), `{token: "private"}`, user, 1))
		if out, err := attempt("y\n", "import", "--no-edit", path); err == nil || strings.Contains(out, "Saved") {
			t.Fatalf("invalid auth accepted: %s", user)
		}
	}
	if len(entries(t, env.store)) != 0 {
		t.Fatal("rejected imports changed library")
	}
}

func TestImportPreviewDuplicatesRefreshAndLegacy(t *testing.T) {
	env := isolate(t)
	server := "https://same.example.invalid"
	path := filepath.Join(env.home, "source.yaml")
	put(t, path, config(server, "test-original")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	if out, err := attempt("all\n\n\n\n\n/cancel\n", "import", path); !errors.Is(err, interaction.ErrCancelled) || strings.Contains(out, "Saved") {
		t.Fatalf("form cancellation: %v\n%s", err, out)
	}
	if _, err := os.Stat(env.root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancel created a library: %v", err)
	}
	out := invoke(t, "all\nShared\nteam-red\nwest,smoke\noriginal description\n\n\n\n\ny\n", "import", path)
	if !strings.Contains(out, "Saved 2 entries") {
		t.Fatal(out)
	}
	// 上下文按字母顺序展示；用原始上下文名定位已入库的 shared。
	original := entries(t, env.store)
	idx := slices.IndexFunc(original, func(entry model.Entry) bool { return entry.Context == "shared" })
	if len(original) != 2 || idx < 0 {
		t.Fatalf("expected two independent contexts; got %d", len(original))
	}
	old := original[idx]
	invoke(t, "Shared\nteam-red\nwest,smoke\noriginal description\ny\n", "edit", old.ID)
	for _, entry := range original {
		if _, err := kube.ReadFile(env.store.Path(entry.ID)); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(env.store.Path(entry.ID)); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("credential file has unsafe permissions: %v, %v", info, err)
		}
	}
	if out := invoke(t, "", "import", "--all-contexts", "--no-edit", path); strings.Count(out, "skip:") != 2 {
		t.Fatalf("duplicate was not skipped: %s", out)
	}
	copyPath := filepath.Join(env.home, "identical-copy.yaml")
	put(t, copyPath, config(server, "test-original"))
	if out := invoke(t, "", "import", "--no-edit", copyPath); !strings.Contains(out, "skip:") {
		t.Fatalf("identical config from a second path was not skipped: %s", out)
	}
	legacy := filepath.Join(env.home, ".kube", "config-other")
	put(t, legacy, config(server, "test-different-auth"))
	defaultLink := filepath.Join(env.home, ".kube", "config")
	if err := os.Symlink("config-other", defaultLink); err != nil {
		t.Fatal(err)
	}
	invoke(t, "y\n", "import", "--legacy", "--no-edit", "--name", "Shared")
	if all := entries(t, env.store); len(all) != 3 {
		t.Fatalf("same context/user/API from a different source must remain independent: %d", len(all))
	}
	if target, err := os.Readlink(defaultLink); err != nil || target != "config-other" {
		t.Fatalf("legacy import changed default: %s (%v)", target, err)
	}
	put(t, path, strings.Replace(config(server, "test-original"), "cluster: cluster", "cluster: missing", 1))
	if _, err := attempt("y\n", "import", "--refresh", "--no-edit", path); err == nil {
		t.Fatal("invalid refresh unexpectedly succeeded")
	}
	before, err := os.ReadFile(env.store.Path(old.ID))
	if err != nil || storage.Digest(before) != old.Digest {
		t.Fatal("failed refresh changed original config")
	}
	put(t, path, config(server, "test-refreshed"))
	if _, err := attempt("n\n", "import", "--refresh", "--no-edit", path); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("refresh confirmation: %v", err)
	}
	invoke(t, "y\n", "import", "--refresh", "--no-edit", "--name", "not applied", path)
	all := entries(t, env.store)
	idx = slices.IndexFunc(all, func(entry model.Entry) bool { return entry.ID == old.ID })
	if len(all) != 3 || idx < 0 {
		t.Fatal("refresh created or removed an entry")
	}
	fresh := all[idx]
	if fresh.Digest == old.Digest || fresh.Name != "Shared" || fresh.Group != "team-red" ||
		fresh.Description != "original description" || !slices.Equal(fresh.Tags, []string{"west", "smoke"}) {
		t.Fatal("refresh did not update config while preserving management information")
	}
}

func TestSearchAmbiguityAndEffectiveCurrent(t *testing.T) {
	env := isolate(t)
	servers := []string{"https://one.example.invalid", "https://two.example.invalid"}
	for i, server := range servers {
		path := filepath.Join(env.home, fmt.Sprintf("source-%d", i))
		put(t, path, config(server, "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", "Shared", "--group", "blue", "--tags", "west", path)
	}
	all := entries(t, env.store)
	out := invoke(t, "", "ls", "--group", "BLUE", "bl wst")
	if strings.Count(out, "\n  Shared ") != 2 || strings.Count(out, "Group: blue") != 2 || strings.Count(out, "Tags: west") != 2 {
		t.Fatalf("search by group and tag did not match:\n%s", out)
	}
	for _, server := range servers {
		if strings.Count(out, "API Server: "+server+"\n") != 1 {
			t.Fatalf("search results must include both matching entries; missing or duplicate API address %q:\n%s", server, out)
		}
	}
	if out := invoke(t, "", "ls", "--group", "other", "bl wst"); strings.Contains(out, "Shared") {
		t.Fatalf("group filter should exclude nonmatching entries:\n%s", out)
	}
	if out := invoke(t, "", "ls", "--group", "BLUE", "bl nonexistent"); strings.Contains(out, "Shared") {
		t.Fatalf("search should exclude entries that match the group but not the query:\n%s", out)
	}
	if out, err := attempt("q\n", "use", "Shared"); !errors.Is(err, interaction.ErrCancelled) || !strings.Contains(out, "Ambiguous") {
		t.Fatalf("ambiguous name: %v\n%s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(env.home, ".kube", "config")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelled selection changed the default")
	}
	invoke(t, "", "use", all[0].ID)
	out = invoke(t, "", "current")
	if !strings.Contains(out, "Managed entry: Shared") || !strings.Contains(out, all[0].ID) {
		t.Fatal(out)
	}
	left, right := filepath.Join(env.home, "external-context"), filepath.Join(env.home, "external-auth")
	put(t, left, `apiVersion: v1
kind: Config
current-context: outside
contexts:
- name: outside
  context: {cluster: cluster, user: operator, namespace: merged}
`)
	put(t, right, config("https://outside.example.invalid", "test-external"))
	t.Setenv("KUBECONFIG", left+":"+right)
	out = invoke(t, "", "current")
	for _, want := range []string{"Context: outside", "Namespace: merged", left, right, "https://outside.example.invalid"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Managed entry:") || !strings.Contains(out, "Outside the library") {
		t.Fatal("library-external merged config was assigned a managed ID")
	}
	t.Setenv("KUBECONFIG", left)
	if _, err := attempt("", "current"); err == nil {
		t.Fatal("invalid explicit KUBECONFIG fell back to the global default")
	}
}
