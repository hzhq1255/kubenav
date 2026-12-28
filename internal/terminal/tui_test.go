package terminal

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
)

func testApp(env sandbox, lang locale.Language) app {
	a := newApp(env.home, env.store)
	a.lang = lang
	return a
}

func TestTUINonTTYOffersAlternativesWithoutControlSequences(t *testing.T) {
	env := isolate(t)
	for _, tc := range []struct{ language, reason string }{
		{"en", "tui requires an interactive terminal"}, {"zh-CN", "TUI 需要在交互式终端中运行"},
	} {
		put(t, env.settingsPath, fmt.Sprintf(`{"language":%q}`, tc.language))
		var out, diag bytes.Buffer
		if code := Execute([]string{"tui"}, strings.NewReader(""), &out, &diag); code != 1 || out.Len() != 0 {
			t.Fatalf("non-interactive tui: exit %d, stdout %q", code, out.String())
		}
		text := diag.String()
		if !strings.Contains(text, tc.reason) || !strings.Contains(text, "kubenav ls") ||
			!strings.Contains(text, "kubenav --help") || strings.ContainsRune(text, '\x1b') {
			t.Fatalf("unexpected diagnostic: %q", text)
		}
	}
}
