package terminal

import (
	"os"
	"strings"
	"testing"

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

func TestImportSymlinkParent(t *testing.T) {
	for _, kind := range []string{"local", "ssh"} {
		t.Run(kind, func(t *testing.T) {
			env := linkedSandbox(t)
			if kind == "ssh" {
				put(t, "bin/ssh", "#!/bin/sh\nfor arg do :; done\nPATH=/usr/bin:/bin exec /bin/sh -c \"$arg\"\n")
				if err := os.Chmod("bin/ssh", 0700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", env.home+"/bin")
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
				plan, problems, err := importconfig.New(env.home, env.store).PlanRefresh(t.Context(), entry.ID)
				if err != nil || len(problems) != 0 || plan.Items()[0].Server != want {
					t.Fatalf("refresh by stored locator: %v, %v", problems, err)
				}
			}
		})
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
