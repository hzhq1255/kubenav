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
