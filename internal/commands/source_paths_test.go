package commands

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func linkedSandbox(t *testing.T) commandtest.Sandbox {
	t.Helper()
	env := commandtest.Isolate(t)
	t.Chdir(env.Home)
	if err := os.MkdirAll("other/sub", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/sub", "link"); err != nil {
		t.Fatal(err)
	}
	return env
}

func mockPathSSH(t *testing.T, env commandtest.Sandbox) {
	t.Helper()
	t.Setenv("MOCK_SSH_HOME", ".")
	clitest.Put(t, "bin/ssh", `#!/bin/sh
cd -P "$MOCK_SSH_HOME" || exit 1
for arg do :; done
PATH=/usr/bin:/bin exec /bin/sh -c "$arg"
`)
	if err := os.Chmod("bin/ssh", 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", env.Home+"/bin")
}

func TestImportSymlinkParent(t *testing.T) {
	for _, kind := range []string{"local", "ssh"} {
		t.Run(kind, func(t *testing.T) {
			env := linkedSandbox(t)
			if kind == "ssh" {
				mockPathSSH(t, env)
			}
			load := func(path string) {
				t.Helper()
				args := []string{"import", "--no-edit", "--refresh"}
				if kind == "ssh" {
					args = append(args, "--ssh", "mock", "--remote-path")
				}
				invoke(t, "y\n", append(args, path)...)
			}
			clitest.Put(t, "config", commandtest.Config("https://old.invalid", "old"))
			load("config")
			old := commandtest.Entries(t, env.Store)[0]
			clitest.Put(t, "config", commandtest.Config("https://changed.invalid", "changed"))
			load("~/./config")
			if kind == "local" {
				clitest.Put(t, "config", commandtest.Config("https://changed.invalid", "rotated"))
				load("other/../config")
			}
			if got := commandtest.Entries(t, env.Store); len(got) != 1 || got[0].ID != old.ID || got[0].Digest == old.Digest {
				t.Fatal("ordinary path did not refresh the original entry")
			}
			// 入口文件本身也是软链。CA 相对入口目录，其他引用还需逐段解析 link/..。
			if err := os.Symlink("../payload", "other/config"); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll("refs/sub", 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../refs/sub", "other/link"); err != nil {
				t.Fatal(err)
			}
			payload := strings.Replace(commandtest.Config("https://other.invalid", "unused"), "cluster: {server:", "cluster: {certificate-authority: ca, server:", 1)
			payload = strings.Replace(payload, `user: {token: "unused"}`, `user: {tokenFile: link/../token, client-certificate: link/../cert, client-key: link/../key}`, 1)
			clitest.Put(t, "payload", payload)
			for _, name := range []string{"token", "cert", "key"} {
				clitest.Put(t, "other/"+name, "wrong")
				clitest.Put(t, "refs/"+name, name)
			}
			clitest.Put(t, "ca", "wrong")
			clitest.Put(t, "other/ca", "ca")
			load("~/link/../config")
			all := commandtest.Entries(t, env.Store)
			if len(all) != 2 {
				t.Fatal("link/../config matched the old source")
			}
			for _, entry := range all {
				want := "https://other.invalid"
				if entry.ID == old.ID {
					want = "https://changed.invalid"
				} else {
					data, err := os.ReadFile(env.Store.Path(entry.ID))
					if err != nil {
						t.Fatal(err)
					}
					parsed, err := kube.Parse(data)
					if err != nil {
						t.Fatal(err)
					}
					u := parsed.AuthInfos["operator"]
					if string(parsed.Clusters["cluster"].CertificateAuthorityData) != "ca" || u.Token != "token" || string(u.ClientCertificateData) != "cert" || string(u.ClientKeyData) != "key" {
						t.Fatal("embedded credentials came from the wrong directory")
					}
				}
				plan, problems, err := newApp(env.Home, env.Store).importer.PlanRefresh(t.Context(), entry.ID)
				if err != nil || len(problems) != 0 || plan.Items()[0].Server != want {
					t.Fatalf("refresh by stored locator: %v, %v", problems, err)
				}
			}
		})
	}
}

func rotateSourceLink(t *testing.T) {
	t.Helper()
	if err := os.Symlink("other", "next"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("next", "link"); err != nil {
		t.Fatal(err)
	}
}

func TestImportRotatedLinkPrefersStoredLocator(t *testing.T) {
	env := linkedSandbox(t)
	clitest.Put(t, "config", commandtest.Config("https://a.invalid", "a"))
	clitest.Put(t, "other/config", commandtest.Config("https://b.invalid", "b"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "A", "--group", "keep", "config")
	a := commandtest.Entries(t, env.Store)[0]
	a.Probe = model.Probe{Time: time.Unix(1700000000, 0).UTC(), Status: "available", Version: "v1.30.0"}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: a}})
	}); err != nil {
		t.Fatal(err)
	}
	const locator = "link/../config"
	invoke(t, "y\n", "import", "--no-edit", "--name", "B", locator)
	before := commandtest.Entries(t, env.Store)
	if len(before) != 2 {
		t.Fatal("expected two independent sources")
	}
	rotateSourceLink(t)
	clitest.Put(t, "config", commandtest.Config("https://rotated.invalid", "rotated"))
	invoke(t, "y\n", "import", "--no-edit", "--refresh", "./link//../config")
	after := commandtest.Entries(t, env.Store)
	if len(after) != 2 {
		t.Fatal("refresh changed entry count")
	}
	for _, entry := range before {
		i := slices.IndexFunc(after, func(e model.Entry) bool { return e.ID == entry.ID })
		if i < 0 {
			t.Fatal("refresh replaced an existing entry")
		}
		got := after[i]
		data, err := os.ReadFile(env.Store.Path(entry.ID))
		if err != nil || storage.Digest(data) != got.Digest {
			t.Fatal("managed file does not match its directory digest")
		}
		if entry.ID == a.ID {
			if !reflect.DeepEqual(got, entry) || got.Probe.Status != "available" {
				t.Error("refresh changed A's digest, metadata or probe history")
			}
		} else if got.Source != entry.Source || got.Name != "B" || got.Digest == entry.Digest {
			t.Error("refresh did not update B in place")
		}
	}
}

func TestImportRejectsSourceAliasAfterPreview(t *testing.T) {
	env := linkedSandbox(t)
	clitest.Put(t, "config", commandtest.Config("https://a.invalid", "a"))
	clitest.Put(t, "other/config", commandtest.Config("https://b.invalid", "b"))
	invoke(t, "y\n", "import", "--no-edit", "config")
	invoke(t, "y\n", "import", "--no-edit", "link/../config")
	clitest.Put(t, "other/config", commandtest.Config("https://changed.invalid", "changed"))
	importer := newApp(env.Home, env.Store).importer
	sources, err := importer.ImportSources(importing.ImportSource{Kind: importing.LocalFile, Locator: "link/../config"})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	draft := importing.NewImportDraft()
	if problems := draft.Add(t.Context(), opened, []string{"shared"}, model.Metadata{}); len(problems) != 0 {
		t.Fatal(problems)
	}
	plan, _, err := importer.PlanImport(draft, true)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟预览后出现另一个使用旧拼写的同来源条目。
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		all, err := tx.List()
		if err != nil {
			return err
		}
		for _, e := range all {
			if e.Source.Locator == env.Home+"/config" {
				e.Source.Locator = env.Home + "/./link//../config"
				return tx.Apply([]storage.Change{{Entry: e}})
			}
		}
		return os.ErrNotExist
	}); err != nil {
		t.Fatal(err)
	}
	before := commandtest.Entries(t, env.Store)
	if result, err := plan.Commit(); err == nil || len(result.IDs) != 0 {
		t.Fatal("ambiguous commit selected an entry")
	}
	if _, _, err := importer.PlanImport(draft, true); err == nil || !reflect.DeepEqual(before, commandtest.Entries(t, env.Store)) {
		t.Fatal("ambiguous preview selected an entry or changed the library")
	}
}

func TestImportOpenPinsSymlinkParent(t *testing.T) {
	t.Run("local", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.LocalFile, Locator: "link/../config"})
	})
	t.Run("ssh", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.SSHHost, Locator: "mock", Path: "-set's link/../config"})
	})
	t.Run("local-current", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.LocalFile, Locator: "current/config"})
	})
	t.Run("ssh-current", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.SSHHost, Locator: "mock", Path: "current/config"})
	})
	t.Run("ssh-parent-current", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.SSHHost, Locator: "mock", Path: "../current/config"})
	})
	t.Run("ssh-login", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.SSHHost, Locator: "mock", Path: "config"})
	})
	t.Run("ssh-login-tilde", func(t *testing.T) {
		checkPinnedSource(t, importing.ImportSource{Kind: importing.SSHHost, Locator: "mock", Path: "~/config"})
	})
}

func checkPinnedSource(t *testing.T, request importing.ImportSource) {
	t.Helper()
	env := linkedSandbox(t)
	if request.Kind == importing.SSHHost {
		mockPathSSH(t, env)
		if err := os.Symlink("link", "-set's link"); err != nil {
			t.Fatal(err)
		}
	}
	clitest.Put(t, "payload", strings.Replace(commandtest.Config("https://original.invalid", "unused"), `token: "unused"`, "tokenFile: token", 1))
	if err := os.Symlink("../payload", "other/config"); err != nil {
		t.Fatal(err)
	}
	clitest.Put(t, "other/token", "original")
	clitest.Put(t, "token", "rotated")
	clitest.Put(t, "config", commandtest.Config("https://rotated.invalid", "rotated"))
	if err := os.Symlink("other", "current"); err != nil {
		t.Fatal(err)
	}
	if request.Path == "config" || request.Path == "~/config" {
		t.Setenv("MOCK_SSH_HOME", env.Home+"/current")
	}
	if request.Path == "../current/config" {
		if err := os.Mkdir("remote", 0700); err != nil {
			t.Fatal(err)
		}
		t.Chdir("remote")
	}
	importer := newApp(env.Home, env.Store).importer
	sources, err := importer.ImportSources(request)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", env.Home+"/rotated"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(env.Home+"/rotated", env.Home+"/current"); err != nil {
		t.Fatal(err)
	}
	if request.Path != "../current/config" {
		rotateSourceLink(t)
	}
	draft := importing.NewImportDraft()
	if problems := draft.Add(t.Context(), opened, []string{"shared"}, model.Metadata{}); len(problems) != 0 {
		t.Fatal(problems)
	}
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Commit(); err != nil {
		t.Fatal(err)
	}
	entry := commandtest.Entries(t, env.Store)[0]
	data, err := os.ReadFile(env.Store.Path(entry.ID))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := kube.Parse(data)
	if err != nil || parsed.Clusters["cluster"].Server != "https://original.invalid" || parsed.AuthInfos["operator"].Token != "original" {
		t.Fatal("source rotation mixed the original config with a different credential directory")
	}
}

func TestSSHStoredPathLiteralAndCleanAlias(t *testing.T) {
	env := linkedSandbox(t)
	mockPathSSH(t, env)
	clitest.Put(t, "remote/~/marker", "")
	clitest.Put(t, "remote/config", commandtest.Config("https://literal.invalid", "literal"))
	clitest.Put(t, "config", commandtest.Config("https://wrong.invalid", "wrong"))
	clitest.Put(t, "shared/config", commandtest.Config("https://old.invalid", "old"))
	t.Chdir("remote")
	load := func(path string) {
		t.Helper()
		invoke(t, "y\n", "import", "--refresh", "--no-edit", "--ssh", "mock", "--remote-path", path)
	}
	load("~/~/../config")
	first := commandtest.Entries(t, env.Store)[0]
	plan, problems, err := newApp(env.Home, env.Store).importer.PlanRefresh(t.Context(), first.ID)
	if first.Source.Path != "~/../config" || err != nil || len(problems) != 0 || plan.Items()[0].Server != "https://literal.invalid" {
		t.Error("stored path expanded a literal tilde during refresh")
	}
	load("../shared/config")
	before := commandtest.Entries(t, env.Store)
	clitest.Put(t, "../shared/config", commandtest.Config("https://changed.invalid", "changed"))
	load(".././shared//config")
	after := commandtest.Entries(t, env.Store)
	if len(before) != 2 || len(after) != 2 {
		t.Fatal("redundant path components created a duplicate source")
	}
	for _, old := range before {
		if old.ID != first.ID && !slices.ContainsFunc(after, func(e model.Entry) bool {
			return e.ID == old.ID && e.Source.Path == "../shared/config" && e.Digest != old.Digest
		}) {
			t.Fatal("old SSH locator was not refreshed in place")
		}
	}
}

func TestSSHAbsoluteRootParentMatchesOldSource(t *testing.T) {
	env := linkedSandbox(t)
	mockPathSSH(t, env)
	load := func(path string) {
		t.Helper()
		invoke(t, "y\n", "import", "--refresh", "--no-edit", "--ssh", "mock", "--remote-path", path)
	}
	clitest.Put(t, "config", commandtest.Config("https://old.invalid", "old"))
	load(env.Home + "/config")
	old := commandtest.Entries(t, env.Store)[0]
	clitest.Put(t, "config", commandtest.Config("https://changed.invalid", "changed"))
	load("/.././/.." + env.Home + "/config")
	if got := commandtest.Entries(t, env.Store); len(got) != 1 || got[0].ID != old.ID || got[0].Source != old.Source || got[0].Digest == old.Digest {
		t.Fatal("absolute root parents did not refresh the old SSH source")
	}
}

func TestSSHRejectsUnsafePhysicalDirectory(t *testing.T) {
	env := linkedSandbox(t)
	mockPathSSH(t, env)
	clitest.Put(t, "bin/ssh", `#!/bin/sh
for arg do :; done
case "$arg" in
  'cd -P '*) /bin/cat response ;;
  *) : > unexpected-read ;;
esac
`)
	for _, response := range []string{"secret\n", "/secret\n/banner\n", "/secret", "/secret/../other\n", "/secret\x00\n", "/secret\xff\n"} {
		clitest.Put(t, "response", response)
		out, err := attempt("y\n", "import", "--no-edit", "--ssh", "mock", "--remote-path", "link/../config")
		if err == nil || !strings.Contains(out, "SSH read failed") || strings.Contains(out+err.Error(), "secret") {
			t.Fatal("unsafe remote response was accepted or exposed")
		}
	}
	if _, err := os.Stat("unexpected-read"); !os.IsNotExist(err) || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("invalid remote directory allowed a file read or write")
	}
}

func TestImportExecEquivalentParent(t *testing.T) {
	env := linkedSandbox(t)
	if err := os.Symlink("other", "alias"); err != nil {
		t.Fatal(err)
	}
	clitest.Put(t, "other/config", strings.Replace(commandtest.Config("https://exec.invalid", "unused"), `token: "unused"`, `exec: {command: tools/../auth, apiVersion: client.authentication.k8s.io/v1, interactiveMode: Never}`, 1))
	invoke(t, "y\n", "import", "--no-edit", "alias/config")
	old := commandtest.Entries(t, env.Store)[0]
	invoke(t, "y\n", "import", "--no-edit", "--refresh", "alias/sub/../config")
	got := commandtest.Entries(t, env.Store)
	if len(got) != 1 || got[0].ID != old.ID || got[0].Digest != old.Digest {
		t.Fatal("equivalent source produced different exec bytes")
	}
	data, err := os.ReadFile(env.Store.Path(old.ID))
	if err != nil || !strings.Contains(string(data), "/alias/tools/../auth") {
		t.Fatal("relative command components were lost")
	}
}

func TestInaccessibleParentRejected(t *testing.T) {
	env := linkedSandbox(t)
	clitest.Put(t, "config", commandtest.Config("https://decoy.invalid", "decoy"))
	if err := os.Mkdir("blocked", 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("blocked/../"); !os.IsPermission(err) {
		t.Skip("requires a user subject to directory search permissions")
	}
	_, err := attempt("y\n", "import", "--no-edit", "blocked/../config")
	if err == nil || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Error("import bypassed an inaccessible directory")
	}
	_, err = attempt("", "backup", "blocked/../snapshot")
	if _, statErr := os.Stat("snapshot"); err == nil || !os.IsNotExist(statErr) {
		t.Error("backup bypassed an inaccessible directory")
	}
}

func TestBrokenSymlinkParent(t *testing.T) {
	env := linkedSandbox(t)
	clitest.Put(t, "config", commandtest.Config("https://decoy.invalid", "decoy"))
	if err := os.Remove("other/sub"); err != nil {
		t.Fatal(err)
	}
	if _, err := attempt("y\n", "import", "--no-edit", "link/../config"); err == nil || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Error("import followed a broken path to the decoy")
	}
	_, err := attempt("", "backup", "link/../snapshot")
	if _, statErr := os.Lstat("snapshot"); err == nil || !os.IsNotExist(statErr) {
		t.Error("backup bypassed a broken link")
	}
}

func TestBackupRestoreSymlinkParent(t *testing.T) {
	env := linkedSandbox(t)
	clitest.Put(t, "config", commandtest.Config("https://saved.invalid", "saved"))
	invoke(t, "y\n", "import", "--no-edit", "config")
	clitest.Put(t, "snapshot", "decoy")
	t.Run("backup", func(t *testing.T) {
		invoke(t, "", "backup", "link/../snapshot")
		if info, err := os.Stat("other/snapshot"); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("backup destination: %v, %v", info, err)
		}
		if _, err := attempt("", "backup", "link/../snapshot"); err == nil {
			t.Fatal("overwrote existing backup")
		}
		if err := os.Symlink("missing", "other/dangling"); err != nil {
			t.Fatal(err)
		}
		_, err := attempt("", "backup", "link/../dangling")
		if _, statErr := os.Lstat("other/missing"); err == nil || !os.IsNotExist(statErr) {
			t.Fatal("backup followed a dangling final symlink")
		}
	})
	t.Run("restore", func(t *testing.T) {
		invoke(t, "", "backup", "other/input")
		clitest.Put(t, "input", "decoy")
		invoke(t, "y\n", "restore", "--to", "restored", "~/link/../input")
		store, err := storage.New("restored")
		if err != nil {
			t.Fatal(err)
		}
		if got := commandtest.Entries(t, store); len(got) != 1 || got[0].ID != commandtest.Entries(t, env.Store)[0].ID {
			t.Fatal("wrong restored entry")
		}
	})
}
