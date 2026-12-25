package terminal

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
)

func linkedSandbox(t *testing.T) sandbox {
	t.Helper()
	env := isolate(t)
	t.Chdir(env.home)
	if err := os.MkdirAll("other/sub", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/sub", "link"); err != nil {
		t.Fatal(err)
	}
	return env
}

func mockPathSSH(t *testing.T, env sandbox) {
	t.Helper()
	t.Setenv("MOCK_SSH_HOME", ".")
	put(t, "bin/ssh", `#!/bin/sh
cd -P "$MOCK_SSH_HOME" || exit 1
for arg do :; done
PATH=/usr/bin:/bin exec /bin/sh -c "$arg"
`)
	if err := os.Chmod("bin/ssh", 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", env.home+"/bin")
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
			put(t, "config", config("https://old.invalid", "old"))
			load("config")
			old := entries(t, env.store)[0]
			put(t, "config", config("https://changed.invalid", "changed"))
			load("~/./config")
			if kind == "local" {
				put(t, "config", config("https://changed.invalid", "rotated"))
				load("other/../config")
			}
			if got := entries(t, env.store); len(got) != 1 || got[0].ID != old.ID || got[0].Digest == old.Digest {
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
			payload := strings.Replace(config("https://other.invalid", "unused"), "cluster: {server:", "cluster: {certificate-authority: ca, server:", 1)
			payload = strings.Replace(payload, `user: {token: "unused"}`, `user: {tokenFile: link/../token, client-certificate: link/../cert, client-key: link/../key}`, 1)
			put(t, "payload", payload)
			for _, name := range []string{"token", "cert", "key"} {
				put(t, "other/"+name, "wrong")
				put(t, "refs/"+name, name)
			}
			put(t, "ca", "wrong")
			put(t, "other/ca", "ca")
			load("~/link/../config")
			all := entries(t, env.store)
			if len(all) != 2 {
				t.Fatal("link/../config matched the old source")
			}
			for _, entry := range all {
				want := "https://other.invalid"
				if entry.ID == old.ID {
					want = "https://changed.invalid"
				} else {
					data, err := os.ReadFile(env.store.Path(entry.ID))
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
				plan, problems, err := newApp(env.home, env.store).importer.PlanRefresh(t.Context(), entry.ID)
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
	put(t, "config", config("https://a.invalid", "a"))
	put(t, "other/config", config("https://b.invalid", "b"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "A", "--group", "keep", "config")
	a := entries(t, env.store)[0]
	a.Probe = catalog.Probe{Time: time.Unix(1700000000, 0).UTC(), Status: "available", Version: "v1.30.0"}
	if err := env.store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: a}})
	}); err != nil {
		t.Fatal(err)
	}
	const locator = "link/../config"
	invoke(t, "y\n", "import", "--no-edit", "--name", "B", locator)
	before := entries(t, env.store)
	if len(before) != 2 {
		t.Fatal("expected two independent sources")
	}
	rotateSourceLink(t)
	put(t, "config", config("https://rotated.invalid", "rotated"))
	invoke(t, "y\n", "import", "--no-edit", "--refresh", "./link//../config")
	after := entries(t, env.store)
	if len(after) != 2 {
		t.Fatal("refresh changed entry count")
	}
	for _, entry := range before {
		i := slices.IndexFunc(after, func(e catalog.Entry) bool { return e.ID == entry.ID })
		if i < 0 {
			t.Fatal("refresh replaced an existing entry")
		}
		got := after[i]
		data, err := os.ReadFile(env.store.Path(entry.ID))
		if err != nil || library.Digest(data) != got.Digest {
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
	put(t, "config", config("https://a.invalid", "a"))
	put(t, "other/config", config("https://b.invalid", "b"))
	invoke(t, "y\n", "import", "--no-edit", "config")
	invoke(t, "y\n", "import", "--no-edit", "link/../config")
	put(t, "other/config", config("https://changed.invalid", "changed"))
	importer := newApp(env.home, env.store).importer
	sources, err := importer.ImportSources(importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: "link/../config"})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	draft := importconfig.NewImportDraft()
	if problems := draft.Add(t.Context(), opened, []string{"shared"}, catalog.Metadata{}); len(problems) != 0 {
		t.Fatal(problems)
	}
	plan, _, err := importer.PlanImport(draft, true)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟预览后出现另一个使用旧拼写的同来源条目。
	if err := env.store.With(func(tx *library.Session) error {
		all, err := tx.List()
		if err != nil {
			return err
		}
		for _, e := range all {
			if e.Source.Locator == env.home+"/config" {
				e.Source.Locator = env.home + "/./link//../config"
				return tx.Apply([]library.Change{{Entry: e}})
			}
		}
		return os.ErrNotExist
	}); err != nil {
		t.Fatal(err)
	}
	before := entries(t, env.store)
	if result, err := plan.Commit(); err == nil || len(result.IDs) != 0 {
		t.Fatal("ambiguous commit selected an entry")
	}
	if _, _, err := importer.PlanImport(draft, true); err == nil || !reflect.DeepEqual(before, entries(t, env.store)) {
		t.Fatal("ambiguous preview selected an entry or changed the library")
	}
}

func TestImportOpenPinsSymlinkParent(t *testing.T) {
	t.Run("local", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: "link/../config"})
	})
	t.Run("ssh", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.SSHHost, Locator: "mock", Path: "-set's link/../config"})
	})
	t.Run("local-current", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: "current/config"})
	})
	t.Run("ssh-current", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.SSHHost, Locator: "mock", Path: "current/config"})
	})
	t.Run("ssh-parent-current", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.SSHHost, Locator: "mock", Path: "../current/config"})
	})
	t.Run("ssh-login", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.SSHHost, Locator: "mock", Path: "config"})
	})
	t.Run("ssh-login-tilde", func(t *testing.T) {
		checkPinnedSource(t, importconfig.ImportSource{Kind: importconfig.SSHHost, Locator: "mock", Path: "~/config"})
	})
}

func checkPinnedSource(t *testing.T, request importconfig.ImportSource) {
	t.Helper()
	env := linkedSandbox(t)
	if request.Kind == importconfig.SSHHost {
		mockPathSSH(t, env)
		if err := os.Symlink("link", "-set's link"); err != nil {
			t.Fatal(err)
		}
	}
	put(t, "payload", strings.Replace(config("https://original.invalid", "unused"), `token: "unused"`, "tokenFile: token", 1))
	if err := os.Symlink("../payload", "other/config"); err != nil {
		t.Fatal(err)
	}
	put(t, "other/token", "original")
	put(t, "token", "rotated")
	put(t, "config", config("https://rotated.invalid", "rotated"))
	if err := os.Symlink("other", "current"); err != nil {
		t.Fatal(err)
	}
	if request.Path == "config" || request.Path == "~/config" {
		t.Setenv("MOCK_SSH_HOME", env.home+"/current")
	}
	if request.Path == "../current/config" {
		if err := os.Mkdir("remote", 0700); err != nil {
			t.Fatal(err)
		}
		t.Chdir("remote")
	}
	importer := newApp(env.home, env.store).importer
	sources, err := importer.ImportSources(request)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sources[0].Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", env.home+"/rotated"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(env.home+"/rotated", env.home+"/current"); err != nil {
		t.Fatal(err)
	}
	if request.Path != "../current/config" {
		rotateSourceLink(t)
	}
	draft := importconfig.NewImportDraft()
	if problems := draft.Add(t.Context(), opened, []string{"shared"}, catalog.Metadata{}); len(problems) != 0 {
		t.Fatal(problems)
	}
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Commit(); err != nil {
		t.Fatal(err)
	}
	entry := entries(t, env.store)[0]
	data, err := os.ReadFile(env.store.Path(entry.ID))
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
	put(t, "remote/~/marker", "")
	put(t, "remote/config", config("https://literal.invalid", "literal"))
	put(t, "config", config("https://wrong.invalid", "wrong"))
	put(t, "shared/config", config("https://old.invalid", "old"))
	t.Chdir("remote")
	load := func(path string) {
		t.Helper()
		invoke(t, "y\n", "import", "--refresh", "--no-edit", "--ssh", "mock", "--remote-path", path)
	}
	load("~/~/../config")
	first := entries(t, env.store)[0]
	plan, problems, err := newApp(env.home, env.store).importer.PlanRefresh(t.Context(), first.ID)
	if first.Source.Path != "~/../config" || err != nil || len(problems) != 0 || plan.Items()[0].Server != "https://literal.invalid" {
		t.Error("stored path expanded a literal tilde during refresh")
	}
	load("../shared/config")
	before := entries(t, env.store)
	put(t, "../shared/config", config("https://changed.invalid", "changed"))
	load(".././shared//config")
	after := entries(t, env.store)
	if len(before) != 2 || len(after) != 2 {
		t.Fatal("redundant path components created a duplicate source")
	}
	for _, old := range before {
		if old.ID != first.ID && !slices.ContainsFunc(after, func(e catalog.Entry) bool {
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
	put(t, "config", config("https://old.invalid", "old"))
	load(env.home + "/config")
	old := entries(t, env.store)[0]
	put(t, "config", config("https://changed.invalid", "changed"))
	load("/.././/.." + env.home + "/config")
	if got := entries(t, env.store); len(got) != 1 || got[0].ID != old.ID || got[0].Source != old.Source || got[0].Digest == old.Digest {
		t.Fatal("absolute root parents did not refresh the old SSH source")
	}
}

func TestSSHRejectsUnsafePhysicalDirectory(t *testing.T) {
	env := linkedSandbox(t)
	mockPathSSH(t, env)
	put(t, "bin/ssh", `#!/bin/sh
for arg do :; done
case "$arg" in
  'cd -P '*) /bin/cat response ;;
  *) : > unexpected-read ;;
esac
`)
	for _, response := range []string{"secret\n", "/secret\n/banner\n", "/secret", "/secret/../other\n", "/secret\x00\n", "/secret\xff\n"} {
		put(t, "response", response)
		out, err := attempt("y\n", "import", "--no-edit", "--ssh", "mock", "--remote-path", "link/../config")
		if err == nil || !strings.Contains(out, "SSH read failed") || strings.Contains(out+err.Error(), "secret") {
			t.Fatal("unsafe remote response was accepted or exposed")
		}
	}
	if _, err := os.Stat("unexpected-read"); !os.IsNotExist(err) || len(entries(t, env.store)) != 0 {
		t.Fatal("invalid remote directory allowed a file read or write")
	}
}

func TestImportExecEquivalentParent(t *testing.T) {
	env := linkedSandbox(t)
	if err := os.Symlink("other", "alias"); err != nil {
		t.Fatal(err)
	}
	put(t, "other/config", strings.Replace(config("https://exec.invalid", "unused"), `token: "unused"`, `exec: {command: tools/../auth, apiVersion: client.authentication.k8s.io/v1, interactiveMode: Never}`, 1))
	invoke(t, "y\n", "import", "--no-edit", "alias/config")
	old := entries(t, env.store)[0]
	invoke(t, "y\n", "import", "--no-edit", "--refresh", "alias/sub/../config")
	got := entries(t, env.store)
	if len(got) != 1 || got[0].ID != old.ID || got[0].Digest != old.Digest {
		t.Fatal("equivalent source produced different exec bytes")
	}
	data, err := os.ReadFile(env.store.Path(old.ID))
	if err != nil || !strings.Contains(string(data), "/alias/tools/../auth") {
		t.Fatal("relative command components were lost")
	}
}

func TestInaccessibleParentRejected(t *testing.T) {
	env := linkedSandbox(t)
	put(t, "config", config("https://decoy.invalid", "decoy"))
	if err := os.Mkdir("blocked", 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("blocked/../"); !os.IsPermission(err) {
		t.Skip("requires a user subject to directory search permissions")
	}
	_, err := attempt("y\n", "import", "--no-edit", "blocked/../config")
	if err == nil || len(entries(t, env.store)) != 0 {
		t.Error("import bypassed an inaccessible directory")
	}
	_, err = attempt("", "backup", "blocked/../snapshot")
	if _, statErr := os.Stat("snapshot"); err == nil || !os.IsNotExist(statErr) {
		t.Error("backup bypassed an inaccessible directory")
	}
}

func TestBrokenSymlinkParent(t *testing.T) {
	env := linkedSandbox(t)
	put(t, "config", config("https://decoy.invalid", "decoy"))
	if err := os.Remove("other/sub"); err != nil {
		t.Fatal(err)
	}
	if _, err := attempt("y\n", "import", "--no-edit", "link/../config"); err == nil || len(entries(t, env.store)) != 0 {
		t.Error("import followed a broken path to the decoy")
	}
	_, err := attempt("", "backup", "link/../snapshot")
	if _, statErr := os.Lstat("snapshot"); err == nil || !os.IsNotExist(statErr) {
		t.Error("backup bypassed a broken link")
	}
}

func TestBackupRestoreSymlinkParent(t *testing.T) {
	env := linkedSandbox(t)
	put(t, "config", config("https://saved.invalid", "saved"))
	invoke(t, "y\n", "import", "--no-edit", "config")
	put(t, "snapshot", "decoy")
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
		put(t, "input", "decoy")
		invoke(t, "y\n", "restore", "--to", "restored", "~/link/../input")
		store, err := library.New("restored")
		if err != nil {
			t.Fatal(err)
		}
		if got := entries(t, store); len(got) != 1 || got[0].ID != entries(t, env.store)[0].ID {
			t.Fatal("wrong restored entry")
		}
	})
}
