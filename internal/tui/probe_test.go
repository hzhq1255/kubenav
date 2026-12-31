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
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/rivo/tview"
)

func TestProbeUnsupportedReviewDocument(t *testing.T) {
	rows := []interaction.ProbeRow{{Name: "研发", Result: kube.Result{
		Status: kube.Available, Identity: kube.UnsupportedReview, Version: "v1.35.7",
		ReviewAttempts: []kube.ReviewAttempt{
			{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: 410}, {Version: "v1alpha1", HTTPStatus: 405},
		},
	}}}
	for _, tc := range []struct {
		lang              i18n.Language
		service, identity string
	}{
		{i18n.English, "Service: available", "Identity check: identity unconfirmed: none of the review endpoints are supported"},
		{i18n.SimplifiedChinese, "服务状态：可用", "身份检查：身份未确认：尝试的检查接口均不受支持"},
	} {
		a := app{lang: tc.lang}
		u := terminalUI{backend: a.tuiBackend(), theme: tuiTheme{plain: true}}
		doc := u.probeDocument(rows, 1)
		for _, width := range []int{60, 80, 120} {
			text := u.documentText(doc, width)
			for _, want := range []string{tc.service, tc.identity, "v1.35.7", "v1:404 → v1beta1:410 → v1alpha1:405"} {
				if !strings.Contains(strings.Join(strings.Fields(text), ""), strings.Join(strings.Fields(want), "")) {
					t.Errorf("%d 列缺少 %q：%s", width, want, text)
				}
			}
			for _, line := range strings.Split(text, "\n") {
				if tview.TaggedStringWidth(line) > width {
					t.Errorf("超出 %d 列：%s", width, line)
				}
			}
		}
	}
}

func TestProbeTargetReadDiagnostics(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, i18n.English)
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
	a := testApp(env, i18n.English)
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
		a := app{lang: i18n.English}
		rows := []interaction.ProbeRow{interaction.NewProbeRow("first", "", result, errors.New("private-detail\nsecond"))}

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
	a := testApp(env, i18n.English)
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

	d, quit := startTestUI(t, testApp(env, i18n.English))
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
