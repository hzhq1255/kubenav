package commands

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/settings"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestTUIBackendUsesTerminalSettingsAndStreams(t *testing.T) {
	env := commandtest.Isolate(t)
	clitest.Put(t, env.SettingsPath, defaultSettings)
	lang, err := settings.LoadLanguage(filepath.Dir(env.SettingsPath))
	if err != nil {
		t.Fatal(err)
	}
	a := testApp(env, lang)
	a.stdin, a.out = os.Stdin, os.Stdout
	b := a.tuiOptions().Backend
	if b.Lang != locale.SimplifiedChinese || b.CanAuthenticateSSH == nil {
		t.Fatal("全屏入口未传递默认中文设置或 SSH 前台检查")
	}
	if b.CanAuthenticateSSH() != console.CanAuthenticateSSH(os.Stdin, os.Stdout) {
		t.Fatal("全屏 SSH 资格与进程终端不一致")
	}
	a.lang = locale.English
	a.stdin = strings.NewReader("")
	if redirected := a.tuiOptions().Backend; redirected.Lang != locale.English || redirected.CanAuthenticateSSH() {
		t.Fatal("全屏入口未传递英文设置或允许重定向输入认证")
	}
	a.stdin, a.out = os.Stdin, &bytes.Buffer{}
	if a.tuiOptions().Backend.CanAuthenticateSSH() {
		t.Fatal("全屏入口允许重定向输出认证")
	}
}

func TestTUINonTTYOffersAlternativesWithoutControlSequences(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, tc := range []struct{ language, reason string }{
		{"en", "tui requires an interactive terminal"}, {"zh-CN", "TUI 需要在交互式终端中运行"},
	} {
		clitest.Put(t, env.SettingsPath, fmt.Sprintf(`{"language":%q}`, tc.language))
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
