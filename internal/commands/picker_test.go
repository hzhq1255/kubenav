package commands

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestSwitchMenuShowsNamesWithoutFullIDs(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"alpha", "beta"} {
		path := filepath.Join(env.Home, name+".yaml")
		clitest.Put(t, path, commandtest.Config("https://"+name+".example.invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	output, err := attempt("q\n")
	if !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("取消切换菜单: %v", err)
	}
	for _, want := range []string{"Global default", "1. alpha", "2. beta", "https://alpha.example.invalid", "https://beta.example.invalid"} {
		if !strings.Contains(output, want) {
			t.Errorf("切换菜单缺少 %q: %s", want, output)
		}
	}
	for _, row := range commandtest.Entries(t, env.Store) {
		if strings.Contains(output, row.ID) {
			t.Errorf("切换菜单显示了完整 ID: %s", output)
		}
	}
}

func TestNumberedPickerRejectsHiddenNumbersAndKeepsExplicitID(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.Home, name+".yaml")
		clitest.Put(t, path, commandtest.Config("https://api."+strings.ToLower(name)+".invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	var alpha string
	for _, entry := range commandtest.Entries(t, env.Store) {
		if entry.Name == "Alpha" {
			alpha = entry.ID
		}
	}
	if alpha == "" {
		t.Fatal("缺少 Alpha 条目")
	}
	for _, query := range []string{"/Beta", "/nothing"} {
		var out, stderr bytes.Buffer
		err := run([]string{"use"}, strings.NewReader(query+"\n1\n"), &out, &stderr)
		if err == nil || err.Error() != "invalid selection" || out.Len() != 0 {
			t.Fatalf("%s 后不能执行旧编号：err=%v, stdout=%q", query, err, out.String())
		}
		if query == "/nothing" && !strings.Contains(stderr.String(), "/ to clear") {
			t.Errorf("零匹配应提示恢复操作：%s", stderr.String())
		}
	}
	var menu bytes.Buffer
	a := newApp(env.Home, env.Store)
	a.terminal = true // 输入来自用户，但菜单写入普通 writer，触发行式回退。
	a.console = console.Console{In: bufio.NewReader(strings.NewReader("/api.beta.invalid\n1\n2\n")), Out: &menu}
	got, err := a.picker().Entry("")
	if err != nil || got.Name != "Beta" || !strings.Contains(menu.String(), "Invalid selection.") {
		t.Fatalf("API 搜索应匹配 Beta，拒绝 Alpha 后就地重试: %+v %v\n%s", got, err, &menu)
	}
	a.console.In.Reset(strings.NewReader("/nothing\n" + alpha + "\n"))
	got, err = a.picker().Entry("")
	if err != nil || got.ID != alpha {
		t.Fatalf("完整 ID 应独立于菜单过滤: ID=%q, err=%v", got.ID, err)
	}
	a.console.In.Reset(strings.NewReader("/nothing\n/\n1\n"))
	got, err = a.picker().Entry("")
	if err != nil || got.ID != alpha {
		t.Fatalf("/ 应清除搜索，恢复原编号: ID=%q, err=%v", got.ID, err)
	}
}

// 在编号菜单输出后、读取答复前，让另一调用修改展示过的条目。
type pickerAnswer struct {
	before func()
	*strings.Reader
}

func (r *pickerAnswer) Read(p []byte) (int, error) {
	if r.before != nil {
		r.before()
		r.before = nil
	}
	return r.Reader.Read(p)
}

func TestNumberedPickerRejectsChangedTarget(t *testing.T) {
	unsetShellMarker(t)
	for _, args := range [][]string{{"use"}, {"__kn_env", "select"}, {"shell", "--shell", "/usr/bin/false"}} {
		for _, change := range []string{"rename", "refresh"} {
			t.Run(args[0]+"/"+change, func(t *testing.T) {
				env, _, path := commandtest.ImportListFixtures(t, invoke)
				t.Setenv("TMPDIR", env.Home)
				invoke(t, "", "use", "Alpha")
				a := testApp(env, locale.English)
				initial := a.environment.DefaultID()
				id, err := a.exact("Beta")
				if err != nil {
					t.Fatal(err)
				}
				var out, diag bytes.Buffer
				answer := &pickerAnswer{Reader: strings.NewReader("2\n"), before: func() {
					if !strings.Contains(diag.String(), "beta.example.invalid") {
						t.Fatal("尚未展示目标")
					}
					if change == "refresh" {
						clitest.Put(t, path, commandtest.NamedConfig("beta-ctx", "https://changed.invalid", "prod"))
						invoke(t, "y\n", "import", "--refresh", "--no-edit", path)
						return
					}
					item, err := a.directory.Item(id)
					if err != nil {
						t.Fatal(err)
					}
					edit := item.Metadata()
					edit.Name = "生产禁用"
					if err := a.directory.Edit(item.Entry, edit); err != nil {
						t.Fatal(err)
					}
				}}
				code := Execute(args, answer, &out, &diag)
				if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "switch target changed") || a.environment.DefaultID() != initial {
					t.Fatalf("过期目标未被拒绝：code=%d stdout=%q stderr=%q", code, out.String(), diag.String())
				}
			})
		}
	}
}

type fakeNamespaces struct {
	localCandidates   func(string) (activation.NamespaceCandidates, error)
	candidates        func(string, time.Duration) (activation.NamespaceCandidates, error)
	candidatesContext func(context.Context, string, time.Duration) (activation.NamespaceCandidates, error)
	switchTo          func(string, string) (activation.NamespaceChange, error)
}

func (f fakeNamespaces) LocalCandidates(env string) (activation.NamespaceCandidates, error) {
	return f.localCandidates(env)
}

func (f fakeNamespaces) Candidates(env string, timeout time.Duration) (activation.NamespaceCandidates, error) {
	return f.candidates(env, timeout)
}

func (f fakeNamespaces) CandidatesContext(ctx context.Context, env string, timeout time.Duration, _ *activation.NamespaceTarget) (activation.NamespaceCandidates, error) {
	return f.candidatesContext(ctx, env, timeout)
}

func (f fakeNamespaces) SwitchSelected(env, namespace string, _ activation.NamespaceTarget) (activation.NamespaceChange, error) {
	return f.switchTo(env, namespace)
}

func (f fakeNamespaces) Switch(env, namespace string) (activation.NamespaceChange, error) {
	return f.switchTo(env, namespace)
}

func TestNamespaceDirectSwitch(t *testing.T) {
	env := commandtest.Isolate(t)
	path := filepath.Join(env.Home, "session.yaml")
	t.Setenv("KUBECONFIG", path)
	var out, stderr bytes.Buffer
	a := testApp(env, locale.English)
	a.out = &out
	a.console = console.Console{In: bufio.NewReader(strings.NewReader("")), Out: &stderr}
	a.namespaces = fakeNamespaces{
		switchTo: func(env, namespace string) (activation.NamespaceChange, error) {
			if env != path || namespace != "team-a" {
				t.Fatalf("Switch(%q, %q), want (%q, %q)", env, namespace, path, "team-a")
			}
			return activation.NamespaceChange{Name: "production\nentry", ID: "test-id", Namespace: "team-a"}, nil
		},
	}
	if err := a.executeCobra([]string{"ns", "team-a"}); err != nil ||
		!strings.HasPrefix(out.String(), "Updated namespace: team-a (production�entry)\n") ||
		!strings.Contains(out.String(), "shared managed entry") || stderr.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q, error %v", &out, &stderr, err)
	}
}

func TestNamespaceNumberedMenu(t *testing.T) {
	env := commandtest.Isolate(t)
	path := filepath.Join(env.Home, "effective.yaml")
	clitest.Put(t, path, commandtest.Config("https://namespace.example.invalid", "test-only"))
	t.Setenv("KUBECONFIG", path)
	for _, tc := range []struct {
		name, input string
		names       []string
		online      bool
		reason      string
		lang        locale.Language
		wantOutput  string
		wantError   string
		menuParts   []string
		omit        []string
	}{
		{
			name: "online", input: "1\n", names: []string{"apps"}, online: true, reason: kube.Forbidden, lang: locale.English,
			wantOutput: "Updated namespace: apps (work)\n",
			menuParts:  []string{"Choose a namespace\n", "1.   apps\n", "q or Enter to cancel"},
			omit:       []string{"team", "Server namespaces unavailable"},
		},
		{
			name: "offline zh-CN", input: "1\n", names: []string{"apps", "team"}, reason: kube.Forbidden, lang: locale.SimplifiedChinese,
			wantOutput: "已更新命名空间：apps（work）\n",
			menuParts:  []string{"在线命名空间不可用（权限不足），仅显示本地候选。\n", "1.   apps\n", "2. * team\n", "q 或直接回车取消"},
		},
		{
			name: "offline en", input: "1\n", names: []string{"apps"}, reason: kube.Timeout, lang: locale.English,
			wantOutput: "Updated namespace: apps (work)\n",
			menuParts:  []string{"Server namespaces unavailable (timeout); showing local candidates.\n"},
		},
		{
			name: "offline without reason", input: "q\n", names: []string{"team"}, lang: locale.English,
			omit: []string{"Server namespaces unavailable", "showing local candidates"},
		},
		{
			name: "empty server list", input: "1\n", online: true, lang: locale.English,
			wantError: "No matching namespaces",
			omit:      []string{"team", "Server namespaces unavailable", "Choose a namespace"},
		},
		{name: "q cancels", input: "q\n", names: []string{"team"}, online: true},
		{name: "empty cancels", input: "\n", names: []string{"team"}, online: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, write, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			if _, err := write.WriteString(tc.input); err != nil {
				_ = write.Close()
				t.Fatal(err)
			}
			if err := write.Close(); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			a := testApp(env, tc.lang)
			a.out = &out
			a.terminal = view.IsTerminal(in)
			a.console = console.Console{In: bufio.NewReader(in), Out: &stderr, Lang: tc.lang}
			queried, switched := false, false
			a.namespaces = fakeNamespaces{
				candidates: func(env string, timeout time.Duration) (activation.NamespaceCandidates, error) {
					queried = true
					if env != path || timeout != 5*time.Second {
						t.Fatalf("Candidates(%q, %v), want (%q, 5s)", env, timeout, path)
					}
					return activation.NamespaceCandidates{Names: tc.names, Current: "team", Online: tc.online, Reason: tc.reason}, nil
				},
				switchTo: func(env, namespace string) (activation.NamespaceChange, error) {
					switched = true
					if env != path || namespace != "apps" {
						t.Fatalf("Switch(%q, %q), want (%q, apps)", env, namespace, path)
					}
					return activation.NamespaceChange{Name: "work", Namespace: namespace}, nil
				},
			}
			err = a.executeCobra([]string{"ns"})
			switch {
			case tc.wantError != "":
				if err == nil || err.Error() != tc.wantError || switched {
					t.Errorf("error %v, switched %v; want %q without switch", err, switched, tc.wantError)
				}
			case tc.wantOutput == "":
				if !errors.Is(err, interaction.ErrCancelled) || switched {
					t.Errorf("cancel: error %v, switched %v", err, switched)
				}
			default:
				if err != nil || !switched {
					t.Errorf("select: error %v, switched %v", err, switched)
				}
			}
			if !queried || !strings.HasPrefix(out.String(), tc.wantOutput) ||
				tc.wantOutput != "" && !strings.Contains(out.String(), tc.lang.Text("This updates the shared managed entry for all terminals that use it.")) ||
				tc.wantOutput == "" && out.Len() != 0 {
				t.Errorf("queried %v, stdout %q; want stdout %q", queried, &out, tc.wantOutput)
			}
			for _, part := range tc.menuParts {
				if !strings.Contains(stderr.String(), part) {
					t.Errorf("menu missing %q: %q", part, &stderr)
				}
			}
			for _, part := range tc.omit {
				if strings.Contains(stderr.String(), part) {
					t.Errorf("menu unexpectedly includes %q: %q", part, &stderr)
				}
			}
		})
	}
}
