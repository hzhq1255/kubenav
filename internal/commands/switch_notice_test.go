package commands

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestUseWarnsWhenAdoptingExternalChange(t *testing.T) {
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
		ID: strings.Repeat("e", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest(contents),
	}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: contents}})
	}); err != nil {
		t.Fatal(err)
	}

	first, err := attempt("", "use", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(first, "Config changed") {
		t.Fatalf("首次切换不应提示接管: %q", first)
	}

	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.Store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}
	second, err := attempt("", "use", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second, "Config changed; switching will use the current file.") {
		t.Fatalf("接管切换缺少提示: %q", second)
	}
	if !strings.Contains(second, "Switched global default: alpha") {
		t.Fatalf("切换未完成: %q", second)
	}
}

func TestUseByFullIDReportsAdoption(t *testing.T) {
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
		ID: strings.Repeat("f", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest(contents),
	}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: contents}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.Store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	a := testApp(env, locale.English)
	var output bytes.Buffer
	a.console.Out = &output
	a.out = &output
	if err := a.executeCobra([]string{"use", entry.ID}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Config changed; switching will use the current file.") {
		t.Fatalf("use 按完整 ID 切换时缺少外改提示: %q", output.String())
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
			code := Execute([]string{"use", "Beta"}, strings.NewReader(""), &out, &stderr)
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
			code := Execute([]string{"use", "Beta"}, strings.NewReader(""), &out, &stderr)
			if code != 0 || !strings.HasPrefix(out.String(), "Switched global default: Beta (") || strings.Contains(stderr.String(), "KUBECONFIG") != tc.warn {
				t.Fatalf("code=%d stdout=%q stderr=%q want KUBECONFIG warning=%t", code, &out, &stderr, tc.warn)
			}
		})
	}
}

func TestSwitchNoticeDoesNotAdoptOverride(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	a := testApp(env, locale.English)
	before := commandtest.Entries(t, env.Store)
	path := env.Store.Path(before[0].ID)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	clitest.Put(t, path, string(data)+"\n# external edit\n")
	t.Setenv("KUBECONFIG", path)
	if got := a.switchNotice(before[1].ID, kube.NoRelativeReferences); !strings.Contains(got, "--unset") {
		t.Fatal(got)
	}
	if commandtest.Entries(t, env.Store)[0].Digest != before[0].Digest {
		t.Fatal("提示接管了其他条目的修改")
	}
}

func TestShortcutNotice(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	t.Setenv("KUBECONFIG", strings.TrimSpace(invoke(t, "", "path", "Alpha")))
	for _, alias := range []string{"", "knav"} {
		t.Setenv("KUBENAV_ALIAS", alias)
		for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
			a := testApp(env, lang)
			id, err := a.exact("Beta")
			if err != nil {
				t.Fatal(err)
			}
			got := a.switchNotice(id, kube.NoRelativeReferences)
			if !strings.Contains(got, "zsh") || !strings.Contains(got, "--unset") || strings.Contains(got, "kn") {
				t.Fatalf("alias=%q notice=%q", alias, got)
			}
		}
	}
}

func TestSwitchNoticeLayout(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	clitest.AllowColor(t)
	t.Setenv("KUBECONFIG", strings.TrimSuffix(invoke(t, "", "path", "Alpha"), "\n"))
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		a := testApp(env, lang)
		id, err := a.exact("Beta")
		if err != nil {
			t.Fatal(err)
		}
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				stderr := &clitest.Screen{Width: width}
				a.out, a.console.Out = &bytes.Buffer{}, stderr
				draw := func() string {
					stderr.Reset()
					if err := a.executeCobra([]string{"use", id}); err != nil {
						t.Fatal(err)
					}
					return stderr.String()
				}
				styled := draw()
				plain := clitest.Plain(styled)
				if !strings.Contains(styled, "\x1b[33m") || !strings.Contains(plain, "--unset") || strings.Contains(plain, "当前终端") != (lang == locale.SimplifiedChinese) {
					t.Fatalf("提示：%q", styled)
				}
				for _, line := range strings.Split(plain, "\n") {
					if render.Width(line) > width {
						t.Fatalf("提示超宽：%q", line)
					}
				}
				t.Setenv("NO_COLOR", "")
				if got := draw(); got != plain {
					t.Fatalf("NO_COLOR：%q", got)
				}
				clitest.AllowColor(t)
				t.Setenv("TERM", "dumb")
				if got := draw(); got != plain {
					t.Fatalf("TERM=dumb：%q", got)
				}
			})
		}
	}
}

func TestSwitchNoticeSession(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	t.Setenv("TMPDIR", env.Home)
	invoke(t, "", "use", "Alpha")
	a := testApp(env, locale.English)
	id := a.environment.DefaultID()
	lease, err := a.runtime.Open("session", activation.SwitchTarget{ID: id}, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.runtime.Close(lease); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBENAV_SESSION", lease.ID)
	t.Setenv("KUBECONFIG", lease.Path)
	if got := invoke(t, "", "use", "Beta"); !strings.HasPrefix(got, "Switched session: Beta") || strings.Contains(got, "KUBECONFIG") || a.environment.DefaultID() != id {
		t.Fatal(got)
	}
}
