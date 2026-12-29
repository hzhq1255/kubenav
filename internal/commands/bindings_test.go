package commands

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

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
