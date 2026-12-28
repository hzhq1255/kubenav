package tui

import (
	"errors"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/environment"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestProbeTargetReadDiagnostics(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.directory = failedProbeDirectory{Directory: a.directory}
	d, quit := startTestUI(t, a)
	for _, key := range []string{"p", "P"} {
		d.expect("not probed")
		d.typeText(key)
		d.expect("cannot read probe targets")
		if text, _ := d.snapshot(); strings.Contains(text, "private-") {
			t.Fatal("目标读取错误暴露下游文本")
		}
		d.press(tcell.KeyEscape)
	}
	quit()
}

type failedProbeReload struct{ environment.Directory }

func (failedProbeReload) Catalog() ([]environment.Item, error) {
	return nil, errors.New("private-reload-path")
}

func TestProbeReloadDiagnosticKeepsResult(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.observation = lateCancelProbe{cancel: func() {}}
	d, quit := startTestUI(t, a)
	d.expect("not probed")
	d.ui.screen.QueueUpdate(func() { d.ui.backend.Directory = failedProbeReload{a.directory} })
	d.typeText("p")
	d.expect("Service", "available")
	text, _ := d.snapshot()
	if strings.Contains(text, "private-reload-path") || !strings.Contains(text, "Could not reload the library") {
		t.Error("探测后刷新失败应显示安全提示并保留已完成结果")
	}
	d.press(tcell.KeyEscape)
	quit()
}

func TestProbeHumanDiagnosticsOmitPrivateErrors(t *testing.T) {
	for _, result := range []kube.Result{{}, {Status: kube.Available}} {

		a := app{lang: locale.English}
		rows := []interaction.ProbeRow{interaction.NewProbeRow(a.lang, "first", "", result, errors.New("private-detail\nsecond"))}

		doc := (&terminalUI{backend: a.tuiBackend()}).probeDocument(rows, 1)
		want := "cannot probe this target"
		if result.Status != "" {
			want = "could not save probe history"
		}
		for _, text := range []string{fmt.Sprint(doc)} {
			if strings.Contains(text, "private-detail") || !strings.Contains(text, want) {
				t.Errorf("诊断未脱敏或缺少分类 %q", want)
			}
		}
	}
}
