package integration_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func switchFixture(t *testing.T, digit string) (commandtest.Sandbox, model.Entry, []byte) {
	t.Helper()
	env := commandtest.Isolate(t)
	contents := []byte(`apiVersion: v1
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
`)
	entry := model.Entry{
		ID: strings.Repeat(digit, 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest(contents),
	}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: contents}})
	}); err != nil {
		t.Fatal(err)
	}

	return env, entry, contents
}

func TestUseWarnsWhenAdoptingExternalChange(t *testing.T) {
	env, entry, contents := switchFixture(t, "e")
	first := invoke(t, "", "use", "alpha")
	if strings.Contains(first, "Config changed") {
		t.Fatalf("首次切换不应提示接管: %q", first)
	}

	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.Store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}
	second := invoke(t, "", "use", "alpha")
	if !strings.Contains(second, "Config changed; switching will use the current file.") {
		t.Fatalf("接管切换缺少提示: %q", second)
	}
	if !strings.Contains(second, "Switched global default: alpha") {
		t.Fatalf("切换未完成: %q", second)
	}
}

func TestUseByFullIDReportsAdoption(t *testing.T) {
	env, entry, contents := switchFixture(t, "f")
	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.Store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	output := invoke(t, "", "use", entry.ID)
	if !strings.Contains(output, "Config changed; switching will use the current file.") {
		t.Fatalf("use 按完整 ID 切换时缺少外改提示: %q", output)
	}
}

func TestSwitchNotice(t *testing.T) {
	env, external, other := commandtest.ImportListFixtures(t, invoke)
	clitest.AllowColor(t)
	alpha := strings.TrimSuffix(invoke(t, "", "__kn_env", "select", "Alpha"), "\n")
	beta := strings.TrimSuffix(invoke(t, "", "path", "Beta"), "\n")
	global := filepath.Join(env.Home, ".kube", "config")
	alias := filepath.Join(env.Home, "别名 e\u0301")
	if err := os.Symlink(global, alias); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(env.Home, "hard")
	if err := os.Link(beta, hard); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, value, want string }{
		{"empty", "", ""}, {"same", beta, ""}, {"global", global, ""}, {"alias", alias, ""},
		{"same-list", beta + "::" + alias + ":" + hard, ""},
		{"managed", alpha, "zsh shortcut"}, {"external", external, "still overrides"},
		{"missing", external + ".missing", "still overrides"},
		{"external-list", external + ":" + other, "kubenav current"},
		{"mixed", beta + ":" + external, "kubenav current"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invoke(t, "", "use", "Alpha")
			t.Setenv("KUBECONFIG", tc.value)
			var out, stderr bytes.Buffer
			code := commands.Execute([]string{"use", "Beta"}, strings.NewReader(""), &out, &stderr)
			if code != 0 || !strings.HasPrefix(out.String(), "Switched global default: Beta (") || strings.Contains(out.String(), "KUBECONFIG") {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, &out, &stderr)
			}
			got := stderr.String()
			if (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) || strings.Contains(got, "--unset") != (tc.name == "managed") || strings.ContainsAny(got, "\x1b/") {
				t.Fatalf("意外提示：%q", got)
			}
			if link, err := os.Readlink(global); err != nil || link != beta || os.Getenv("KUBECONFIG") != tc.value {
				t.Fatalf("全局入口或环境不符：%q %v", link, err)
			}
		})
	}
}

func TestSwitchNoticeAliasReferenceBase(t *testing.T) {
	for _, tc := range []struct {
		name, dir, reference string
		warn                 bool
	}{
		{"relative-other-dir", "other", "relative", true},
		{"relative-same-dir", ".kube", "relative", false},
		{"absolute-other-dir", "other", "absolute", false},
		{"no-reference", "other", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _, _ := commandtest.ImportListFixtures(t, invoke)
			invoke(t, "", "use", "Alpha")
			beta := strings.TrimSuffix(invoke(t, "", "path", "Beta"), "\n")
			globalCA := filepath.Join(env.Home, ".kube", "ca.crt")
			clitest.Put(t, globalCA, "global CA")
			clitest.Put(t, filepath.Join(env.Home, "other", "ca.crt"), "other CA")
			if tc.reference != "" {
				ca := "ca.crt"
				if tc.reference == "absolute" {
					ca = globalCA
				}
				// 导入后直接改写受管文件，保留未内嵌的外部引用。
				data := commandtest.NamedConfig("beta-ctx", "https://beta.example.invalid", "")
				clitest.Put(t, beta, strings.Replace(data, "{server:", fmt.Sprintf("{certificate-authority: %q, server:", ca), 1))
			}
			alias := filepath.Join(env.Home, tc.dir, "beta-alias")
			if err := os.Symlink(beta, alias); err != nil {
				t.Fatal(err)
			}
			t.Setenv("KUBECONFIG", alias)
			var out, stderr bytes.Buffer
			code := commands.Execute([]string{"use", "Beta"}, strings.NewReader(""), &out, &stderr)
			if code != 0 || !strings.HasPrefix(out.String(), "Switched global default: Beta (") || strings.Contains(stderr.String(), "KUBECONFIG") != tc.warn {
				t.Fatalf("code=%d stdout=%q stderr=%q want KUBECONFIG warning=%t", code, &out, &stderr, tc.warn)
			}
		})
	}
}
