package commands

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type menuConfirmation func()

func (confirm menuConfirmation) Read(p []byte) (int, error) {
	confirm()
	return copy(p, "\n"), io.EOF
}

type snapshotSource struct {
	local, online activation.NamespaceCandidates
	expected      chan activation.NamespaceTarget
}

func (s snapshotSource) LocalCandidates(string) (activation.NamespaceCandidates, error) {
	return s.local, nil
}

func (s snapshotSource) CandidatesContext(_ context.Context, _ string, _ time.Duration, expected *activation.NamespaceTarget) (activation.NamespaceCandidates, error) {
	if expected == nil {
		return activation.NamespaceCandidates{}, errors.New("missing snapshot")
	}
	s.expected <- *expected
	return s.online, nil
}

type refreshedScreen struct {
	tcell.SimulationScreen
	frames int
}

func (s *refreshedScreen) Show() {
	s.SimulationScreen.Show()
	s.frames++
	// 首帧是本地列表，刷新后才确认。
	if s.frames == 2 {
		_ = s.PostEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	}
}

func TestNamespacePickerKeepsLocalTargetAcrossRefresh(t *testing.T) {
	env := isolate(t)
	snapshot := func(name string) activation.NamespaceCandidates {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://"+name+".invalid", "test"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
		invoke(t, "", "use", name)
		c, err := testApp(env, locale.English).namespaces.LocalCandidates("")
		if err != nil || c.Target == (activation.NamespaceTarget{}) {
			t.Fatalf("读取 %s 快照失败：%v", name, err)
		}
		return c
	}
	local, online := snapshot("alpha"), snapshot("beta")
	if local.Target == online.Target {
		t.Fatal("两个条目的目标快照应不同")
	}
	online.Online, online.Names = true, []string{"server-only"}
	source := snapshotSource{local, online, make(chan activation.NamespaceTarget, 1)}
	screen := &refreshedScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	type selection struct {
		name   string
		target activation.NamespaceTarget
		err    error
	}
	done := make(chan selection, 1)
	go func() {
		name, target, err := selector.ChooseNamespace(screen, locale.English, source, "")
		done <- selection{name, target, err}
	}()
	select {
	case got := <-done:
		if got.err != nil || got.name != "server-only" || got.target != local.Target {
			t.Fatalf("刷新后应保留本地快照：name=%q local=%v err=%v", got.name, got.target == local.Target, got.err)
		}
	case <-time.After(3 * time.Second):
		_ = screen.PostEvent(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
		t.Fatal("刷新后未退出")
	}
	select {
	case target := <-source.expected:
		if target != local.Target {
			t.Fatal("刷新未传递本地目标快照")
		}
	default:
		t.Fatal("刷新缺少预期目标")
	}
}

func TestNumberedNamespaceRejectsStaleCopy(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	for _, name := range []string{"alpha", "beta"} {
		path := filepath.Join(env.home, name+".yaml")
		data := strings.Replace(config("https://"+name+".invalid", "test"), "namespace: team", "namespace: team-"+name, 1)
		data = strings.Replace(data, `user: {token: "test"}`, `user: {exec: {command: unused, apiVersion: client.authentication.k8s.io/v1, interactiveMode: Never}}`, 1)
		put(t, path, data)
		invoke(t, "y\n", "import", "--no-edit", path)
	}
	invoke(t, "", "use", "alpha")
	a := testApp(env, locale.English)
	id := a.environment.DefaultID()
	l, err := a.runtime.Open("run", activation.SwitchTarget{ID: id}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.runtime.Close(l); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBENAV_SESSION", l.ID)
	t.Setenv("KUBECONFIG", l.Path)
	var out, diag bytes.Buffer
	var switched []byte
	// Peek 先拿到编号；读取该行的换行符时，另一调用已在同一副本切换。
	in := io.MultiReader(strings.NewReader("2"), menuConfirmation(func() {
		if !strings.Contains(diag.String(), "2. * team-alpha") {
			t.Fatalf("unexpected menu: %s", diag.String())
		}
		invoke(t, "", "use", "beta")
		switched, err = os.ReadFile(l.Path)
		if err != nil {
			t.Fatal(err)
		}
	}))
	code := Execute([]string{"ns"}, in, &out, &diag)
	after, err := os.ReadFile(l.Path)
	if err != nil || code != 1 || !strings.Contains(diag.String(), "re-run ns") || out.Len() != 0 || !bytes.Equal(after, switched) || a.environment.DefaultID() != id {
		t.Fatalf("stale selection: status=%d, %s %s, read=%v", code, out.String(), diag.String(), err)
	}
	if got := invoke(t, "", "current", "--get-namespace"); got != "team-beta\n" {
		t.Fatal(got)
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
	env := isolate(t)
	path := filepath.Join(env.home, "session.yaml")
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
	env := isolate(t)
	path := filepath.Join(env.home, "effective.yaml")
	put(t, path, config("https://namespace.example.invalid", "test-only"))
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

func TestNamespaceRoutingAndHelp(t *testing.T) {
	env := isolate(t)
	t.Setenv("_KSWITCH_ZSH_WRAPPER", "")
	source := filepath.Join(env.home, "source.yaml")
	put(t, source, config("https://namespace.example.invalid", "test-only"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "ns", source)
	entry := entries(t, env.store)[0]
	if got := invoke(t, "", "--help"); !strings.Contains(got, "kubenav ns [NAMESPACE]") {
		t.Errorf("ns missing from help: %q", got)
	}
	if got := invoke(t, "", "__command_metadata", "commands"); !strings.Contains(got, "\nns\n") {
		t.Errorf("ns missing from command metadata: %q", got)
	}
	var out, stderr bytes.Buffer
	if code := Execute([]string{"ns"}, strings.NewReader(""), &out, &stderr); code != 1 ||
		out.Len() != 0 || !strings.Contains(stderr.String(), "specify a namespace with 'kubenav ns NAMESPACE'") {
		t.Fatalf("bare ns without input: exit %d, stdout %q, stderr %q", code, &out, &stderr)
	}
	if got := invoke(t, "", "path", "ns"); got != env.store.Path(entry.ID)+"\n" {
		t.Errorf("unexpected session path: %q", got)
	}
	if got := invoke(t, "", "use", "ns"); !strings.HasPrefix(got, "Switched global default: ns (") {
		t.Errorf("entry named ns not reachable via use: %q", got)
	}
	if got := invoke(t, "", "ns", "backend"); !strings.HasPrefix(got, "Updated namespace: backend (ns)\n") {
		t.Errorf("unexpected namespace confirmation: %q", got)
	}
	if got := invoke(t, "", "current", "--prompt"); got != "ns\nshared\nbackend\n" {
		t.Errorf("unexpected effective configuration: %q", got)
	}
}

func TestNamespaceInvalidNameLocalized(t *testing.T) {
	env := isolate(t)
	put(t, env.settingsPath, `{"language":"zh-CN"}`)
	longName := strings.Repeat("a", 64)
	for _, tc := range []struct{ arg, want string }{
		{"", "命名空间不能为空。"},
		{"Bad_Name", `命名空间 "Bad_Name" 只能含小写字母、数字或连字符`},
		{longName, `命名空间 "` + longName + `" 不能超过 63 个字符。`},
	} {
		var out, stderr bytes.Buffer
		if code := Execute([]string{"ns", tc.arg}, strings.NewReader(""), &out, &stderr); code != 1 ||
			out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("ns %q: exit %d, stdout %q, stderr %q; want %q", tc.arg, code, &out, &stderr, tc.want)
		}
	}
}
