package integration_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestImportCancelledAndInvalidSources(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, input := range []string{"", "q\n", "unknown\n", "local\n", "local\n\n", "ssh\nexample.invalid\n/cancel\n", "legacy\n"} {
		if out, code := execute(input, "import"); code == 0 || strings.Contains(out, "Saved") {
			t.Fatalf("unexpected import: %q", out)
		}
	}
	path := filepath.Join(env.Home, "invalid.yaml")
	for _, user := range []string{`{client-certificate: missing}`, `{client-key: missing}`, `{client-key-data: YWJj}`, `{exec: {command: ""}}`, `{client-key: key, client-key-data: YWJj}`} {
		clitest.Put(t, path, strings.Replace(commandtest.Config("https://invalid.example", "private"), `{token: "private"}`, user, 1))
		if out, code := execute("y\n", "import", "--no-edit", path); code == 0 || strings.Contains(out, "Saved") {
			t.Fatalf("invalid auth accepted: %s", user)
		}
	}
	if len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("rejected imports changed library")
	}
}

func TestImportPreviewDuplicatesRefreshAndLegacy(t *testing.T) {
	env := commandtest.Isolate(t)
	server := "https://same.example.invalid"
	path := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, path, commandtest.Config(server, "test-original")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	if out, code := execute("all\n\n\n\n\n/cancel\n", "import", path); code != 2 || strings.Contains(out, "Saved") {
		t.Fatalf("form cancellation: %v\n%s", code, out)
	}
	if _, err := os.Stat(env.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancel created a library: %v", err)
	}
	out := invoke(t, "all\nShared\nteam-red\nwest,smoke\noriginal description\n\n\n\n\ny\n", "import", path)
	if !strings.Contains(out, "Saved 2 entries") {
		t.Fatal(out)
	}
	// 上下文按字母顺序展示；用原始上下文名定位已入库的 shared。
	original := commandtest.Entries(t, env.Store)
	idx := slices.IndexFunc(original, func(entry model.Entry) bool { return entry.Context == "shared" })
	if len(original) != 2 || idx < 0 {
		t.Fatalf("expected two independent contexts; got %d", len(original))
	}
	old := original[idx]
	invoke(t, "Shared\nteam-red\nwest,smoke\noriginal description\ny\n", "edit", old.ID)
	for _, entry := range original {
		if _, err := kube.ReadFile(env.Store.Path(entry.ID)); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(env.Store.Path(entry.ID)); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("credential file has unsafe permissions: %v, %v", info, err)
		}
	}
	if out := invoke(t, "", "import", "--all-contexts", "--no-edit", path); strings.Count(out, "skip:") != 2 {
		t.Fatalf("duplicate was not skipped: %s", out)
	}
	copyPath := filepath.Join(env.Home, "identical-copy.yaml")
	clitest.Put(t, copyPath, commandtest.Config(server, "test-original"))
	if out := invoke(t, "", "import", "--no-edit", copyPath); !strings.Contains(out, "skip:") {
		t.Fatalf("identical config from a second path was not skipped: %s", out)
	}
	legacy := filepath.Join(env.Home, ".kube", "config-other")
	clitest.Put(t, legacy, commandtest.Config(server, "test-different-auth"))
	defaultLink := filepath.Join(env.Home, ".kube", "config")
	if err := os.Symlink("config-other", defaultLink); err != nil {
		t.Fatal(err)
	}
	invoke(t, "y\n", "import", "--legacy", "--no-edit", "--name", "Shared")
	if all := commandtest.Entries(t, env.Store); len(all) != 3 {
		t.Fatalf("same context/user/API from a different source must remain independent: %d", len(all))
	}
	if target, err := os.Readlink(defaultLink); err != nil || target != "config-other" {
		t.Fatalf("legacy import changed default: %s (%v)", target, err)
	}
	clitest.Put(t, path, strings.Replace(commandtest.Config(server, "test-original"), "cluster: cluster", "cluster: missing", 1))
	if _, code := execute("y\n", "import", "--refresh", "--no-edit", path); code == 0 {
		t.Fatal("invalid refresh unexpectedly succeeded")
	}
	before, err := os.ReadFile(env.Store.Path(old.ID))
	if err != nil || storage.Digest(before) != old.Digest {
		t.Fatal("failed refresh changed original config")
	}
	clitest.Put(t, path, commandtest.Config(server, "test-refreshed"))
	if _, code := execute("n\n", "import", "--refresh", "--no-edit", path); code != 2 {
		t.Fatalf("refresh confirmation: %v", code)
	}
	invoke(t, "y\n", "import", "--refresh", "--no-edit", "--name", "not applied", path)
	all := commandtest.Entries(t, env.Store)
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
