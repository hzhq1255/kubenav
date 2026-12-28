package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/render"
)

type uiDriver struct {
	t      *testing.T
	ui     *terminalUI
	screen tcell.SimulationScreen
}

func startTestUI(t *testing.T, a app) (uiDriver, func()) {
	t.Helper()
	ui, err := newTerminalUI(a.tuiBackend())
	if err != nil {
		t.Fatal(err)
	}
	sim := tcell.NewSimulationScreen("UTF-8")
	ui.screen.SetScreen(sim)
	sim.SetSize(120, 34)
	finished := make(chan error, 1)
	go func() { finished <- ui.screen.Run() }()
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			ui.screen.Stop()
			<-finished
		}
	})
	quit := func() {
		t.Helper()
		ui.screen.QueueEvent(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone))
		err := <-finished
		stopped = true
		if err != nil {
			t.Fatal(err)
		}
	}
	return uiDriver{t, ui, sim}, quit
}

func (d uiDriver) press(keys ...tcell.Key) {
	d.t.Helper()
	for _, key := range keys {
		d.post(tcell.NewEventKey(key, 0, tcell.ModNone))
	}
}

func (d uiDriver) typeText(text string) {
	d.t.Helper()
	for _, r := range text {
		d.post(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

func (d uiDriver) post(event tcell.Event) {
	d.t.Helper()
	d.ui.screen.QueueEvent(event)
}

func (d uiDriver) dismissIfDialog() {
	d.t.Helper()
	var showing bool
	d.ui.screen.QueueUpdate(func() { showing = d.ui.dialogKey != nil })
	if showing {
		d.press(tcell.KeyEscape)
	}
}

func (d uiDriver) resize(width, height int) {
	d.t.Helper()
	d.ui.screen.QueueUpdateDraw(func() { d.screen.SetSize(width, height) })
}

func (d uiDriver) snapshot() (string, bool) {
	d.t.Helper()
	var output strings.Builder
	var colored bool
	d.ui.screen.QueueUpdate(func() {
		cells, width, _ := d.screen.GetContents()
		for i := 0; i < len(cells); {
			if i > 0 && i%width == 0 {
				output.WriteByte('\n')
			}
			text := string(cells[i].Runes)
			output.WriteString(text)
			fg, bg, _ := cells[i].Style.Decompose()
			colored = colored || fg != tcell.ColorDefault || bg != tcell.ColorDefault
			// 宽字符的第二格可能残留旧模拟数据，但用户看不到。
			i += max(1, render.Width(text))
		}
	})
	return output.String(), colored
}

func (d uiDriver) expect(parts ...string) {
	d.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		output, _ := d.snapshot()
		all := true
		for _, part := range parts {
			all = all && strings.Contains(output, part)
		}
		if all {
			return
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("waiting for %q; screen:\n%s", parts, output)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (d uiDriver) forbid(parts ...string) {
	d.t.Helper()
	output, _ := d.snapshot()
	for _, part := range parts {
		if strings.Contains(output, part) {
			d.t.Fatalf("unexpected %q; screen:\n%s", part, output)
		}
	}
}
