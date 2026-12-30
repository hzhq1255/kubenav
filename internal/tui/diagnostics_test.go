package tui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestTaskSafeDiagnostics(t *testing.T) {
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		env, _, _ := importListFixtures(t)
		d, quit := startTestUI(t, testApp(env, lang))
		for _, tc := range commandtest.DiagnosticCases(t.Context()) {
			d.ui.screen.QueueUpdateDraw(func() {
				d.ui.runTask("Import", func() (tuiOutcome, error) { return tuiOutcome{}, tc.Err })
			})
			d.expect(lang.Text(tc.Want))
			d.forbid("synthetic-private", "token:", lang.Text("cannot probe this target"))
			d.press(tcell.KeyEscape)
		}
		quit()
	}
}
