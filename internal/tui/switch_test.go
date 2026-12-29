package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

func TestTUISwitchReportsOverride(t *testing.T) {
	env := isolate(t)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://"+name+".example.invalid", name))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	t.Setenv("KUBECONFIG", strings.TrimSpace(invoke(t, "", "path", "Alpha")))
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect(">   Alpha")
	d.press(tcell.KeyDown)
	d.typeText("u")
	d.expect("Switched global default: Beta", "KUBECONFIG still overrides", "zsh shortcut", "--unset")
	d.forbid("kn --unset", "kn -e")
	d.press(tcell.KeyEscape)
	quit()
	if got := invoke(t, "", "current", "--get-config-name"); got != "Alpha\n" {
		t.Fatal(got)
	}
}

func TestTUISwitchScopeAndMissingMarker(t *testing.T) {
	env := isolate(t)
	t.Setenv("TMPDIR", env.home)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.home, name+".yaml")
		put(t, path, config("https://"+name+".example.invalid", name))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	invoke(t, "", "use", "Alpha")
	a := testApp(env, locale.English)
	id, err := a.exact("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	l, err := a.runtime.Open("session", activation.SwitchTarget{ID: id}, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.runtime.Close(l); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBECONFIG", l.Path)
	t.Setenv("KUBENAV_SESSION", l.ID)
	d, quit := startTestUI(t, testApp(env, locale.English))
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("u: session", "Global default: Alpha")
	}
	d.press(tcell.KeyDown)
	d.typeText("u")
	d.expect("Switched session: Beta")
	quit()
	if got := invoke(t, "", "current", "--get-config-name"); got != "Beta\n" {
		t.Fatal(got)
	}
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
	d, quit = startTestUI(t, testApp(env, locale.SimplifiedChinese))
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("u: 禁止切换")
	}
	d.press(tcell.KeyDown)
	d.typeText("u")
	d.expect("KUBECONFIG")
	d.press(tcell.KeyEscape)
	quit()
	if a.environment.DefaultID() != id {
		t.Fatal("changed global default")
	}
}

type tuiRemoveAfterPrepare struct{ activation.Environment }

func (s tuiRemoveAfterPrepare) PrepareSwitch(target activation.SwitchTarget) (bool, error) {
	adopted, err := s.Environment.PrepareSwitch(target)
	if err != nil {
		return false, err
	}
	plan, err := s.PlanRemoval(target.ID, "")
	if err != nil {
		return false, err
	}
	return adopted, plan.Commit()
}

func TestReselectMissingTarget(t *testing.T) {
	for _, phase := range []string{"prepare", "commit", "session", "run"} {
		t.Run(phase, func(t *testing.T) {
			env, _, _ := importListFixtures(t)
			t.Setenv("TMPDIR", env.home)
			invoke(t, "", "use", "Alpha")
			a := testApp(env, locale.English)
			global := a.environment.DefaultID()
			missing, hint := "selected entry no longer exists", "select the target again"
			var copyPath string
			var before []byte
			switch phase {
			case "commit":
				a.environment = tuiRemoveAfterPrepare{a.environment}
			case "session", "run":
				lease, err := a.runtime.Open(phase, activation.SwitchTarget{ID: global}, "local")
				if err != nil {
					t.Fatal(err)
				}
				owner := a.runtime
				defer func() {
					if err := owner.Close(lease); err != nil {
						t.Error(err)
					}
				}()
				copyPath = lease.Path
				before, err = os.ReadFile(copyPath)
				if err != nil {
					t.Fatal(err)
				}
				t.Setenv("KUBECONFIG", copyPath)
				t.Setenv("KUBENAV_SESSION", lease.ID)
				a = testApp(env, locale.SimplifiedChinese)
				missing, hint = "所选条目已不存在", "重新选择目标"
			}
			d, quit := startTestUI(t, a)
			d.resize(60, 16)
			d.press(tcell.KeyDown)
			d.expect(">   Beta")
			if phase != "commit" {
				invoke(t, "y\n", "rm", "Beta")
			}
			d.typeText("u")
			d.expect(missing, hint)
			d.press(tcell.KeyEscape)
			d.expect("> * Alpha")
			d.forbid("Beta")
			quit()
			if a.environment.DefaultID() != global {
				t.Fatal("global default changed")
			}
			if copyPath != "" {
				if after, err := os.ReadFile(copyPath); err != nil || !bytes.Equal(before, after) {
					t.Fatalf("copy changed or unreadable: %v", err)
				}
			}
		})
	}
}
