package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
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
		if text := fmt.Sprint(doc); strings.Contains(text, "private-detail") || !strings.Contains(text, want) {
			t.Errorf("诊断未脱敏或缺少分类 %q", want)
		}
	}
}

type cancelBeforeSaveProbe struct{ probe.Observation }

func (cancelBeforeSaveProbe) ProbeEntry(ctx context.Context, _ string, _ time.Duration) (kube.Result, error) {
	<-ctx.Done()
	return kube.Result{Status: kube.Available, Version: "v1.32.7"}, ctx.Err()
}

func TestTUIProbeCancellationBeforeSave(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.observation = cancelBeforeSaveProbe{}
	d, quit := startTestUI(t, a)
	d.expect("not probed")
	d.typeText("P")
	d.expect("Esc Cancel operation")
	d.press(tcell.KeyCtrlC)
	d.expect("v1.32.7", "could not save probe history", "Probe cancelled")
	d.press(tcell.KeyEscape)
	quit()
}

func TestTUIProbeCancellationReachesRequest(t *testing.T) {
	env := isolate(t)
	started, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		close(started)
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	source := filepath.Join(env.home, "probe.yaml")
	put(t, source, config(server.URL, "test-cancelled-probe"))
	invoke(t, "y\n", "import", "--no-edit", source)

	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("not probed")
	d.typeText("P")
	d.expect("Esc Cancel operation")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("probe request did not start")
	}
	d.press(tcell.KeyCtrlC)
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("probe request did not receive cancellation")
	}
	d.expect("Cancelled.", "not probed")
	quit()
	if got := entries(t, env.store)[0]; !got.Probe.Time.IsZero() {
		t.Fatal("cancelled probe was persisted")
	}
}
