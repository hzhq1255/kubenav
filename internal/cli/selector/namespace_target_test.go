package selector_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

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
	services := isolatedLibrary(t)
	snapshot := func(name string) activation.NamespaceCandidates {
		importContext(t, name, "shared", "https://"+name+".invalid")
		invoke(t, "", "use", name)
		c, err := services.Runtime.LocalCandidates("")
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
		name, target, err := selector.ChooseNamespaceForTest(screen, locale.English, source, "")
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
