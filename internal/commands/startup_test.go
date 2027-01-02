package commands

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/settings"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

const defaultSettings = "{\n  \"language\": \"zh-CN\"\n}\n"

func TestSettingsUseXDGAndKeepExistingFiles(t *testing.T) {
	env := commandtest.Isolate(t)
	xdg := filepath.Join(env.Home, "preferences")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	path := filepath.Join(xdg, "kswitch", storage.SettingsFilename)
	if out := invoke(t, "", "__complete"); out != "" {
		t.Fatalf("unexpected completions for empty library: %q", out)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shell completion created settings: %v", err)
	}
	if out := invoke(t, "", "--help"); !strings.Contains(out, "查看实际生效的配置") ||
		!strings.Contains(out, "~/.config/kswitch/config.json") ||
		!strings.Contains(out, "$XDG_CONFIG_HOME/kswitch/config.json）中设置 language") ||
		strings.Contains(out, "--lang") {
		t.Fatalf("unexpected help:\n%s", out)
	}
	assertUnchanged := func(want string) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("settings were modified: %q, %v", got, err)
		}
	}
	assertUnchanged(defaultSettings)

	const existing = "{\n  \"language\": \"en\",\n  \"custom\": {\"keep\": true}\n}\n"
	clitest.Put(t, path, existing)
	if out := invoke(t, "", "--help"); !strings.Contains(out, "Show the effective kubeconfig") {
		t.Fatalf("did not apply saved language:\n%s", out)
	}
	assertUnchanged(existing)
	if out, err := attempt("", "tui"); err == nil || err.Error() != "tui requires an interactive terminal" {
		t.Fatalf("TUI did not pick saved English: %q, %v", out, err)
	}

	for _, malformed := range []string{`{"language":`, `{"language":"fr"}`, `null`} {
		clitest.Put(t, path, malformed)
		if _, err := attempt("", "ls"); err == nil || !strings.Contains(err.Error(), storage.SettingsFilename) {
			t.Fatalf("missing configuration error: %v", err)
		}
		assertUnchanged(malformed)
	}
	if _, err := os.Lstat(filepath.Join(env.Root, storage.SettingsFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("KUBENAV_HOME unexpectedly contains preferences: %v", err)
	}
}

func TestChineseCLIWorkflowLeavesScriptDataUntranslated(t *testing.T) {
	env := commandtest.Isolate(t)
	assertOutput := func(out string, values ...string) {
		t.Helper()
		for _, value := range values {
			if !strings.Contains(out, value) {
				t.Fatalf("missing %q in:\n%s", value, out)
			}
		}
	}
	assertOutput(invoke(t, "", "--help"), "Show the effective kubeconfig")
	if err := os.Remove(env.SettingsPath); err != nil {
		t.Fatal(err)
	}
	assertOutput(invoke(t, "", "--help"), "查看实际生效的配置")
	source := filepath.Join(env.Home, "demo.yaml")
	clitest.Put(t, source, commandtest.Config("https://cli.example.invalid", "test-cli")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	var diag bytes.Buffer
	if code := Execute([]string{"import"}, strings.NewReader("1\n"+source+"\nq\n"), &bytes.Buffer{}, &diag); code != 2 {
		t.Fatalf("unexpected cancellation: %d", code)
	}
	assertOutput(diag.String(), "导入来源", "本地 kubeconfig 路径", "选择上下文", "kubenav: 已取消")
	output := invoke(t, "\n生产环境\n研发\n标签\n说明\n是\n", "import", source)
	assertOutput(output, "名称", "分组", "导入预览", "直接回车取消", "已保存 1 个条目")
	assertOutput(invoke(t, "", "ls", "--status", "未探测"), "名称", "可用性", "生产环境", "研发", "未知")
	assertOutput(invoke(t, "", "ls", "--help"), "24", "probe", "show")
	assertOutput(invoke(t, "", "ls", "--status", "not probed"), "可用性", "生产环境")
	item := commandtest.Entries(t, env.Store)[0]
	assertOutput(invoke(t, "", "show", item.ID), "集群引用：cluster", "描述：说明")
	assertOutput(invoke(t, "", "use", item.ID), "已切换全局默认：生产环境")
	assertOutput(invoke(t, "", "current"), "上下文：shared", "受管条目：生产环境")
	if value := invoke(t, "", "current", "--prompt"); value != "生产环境\nshared\nteam\n" {
		t.Fatalf("unexpected prompt fields: %q", value)
	}
	if value := invoke(t, "", "__complete"); value != item.ID+"\n生产环境\n" {
		t.Fatalf("unexpected completion fields: %q", value)
	}
	if value := invoke(t, "", "path", item.ID); value != env.Store.Path(item.ID)+"\n" {
		t.Fatalf("unexpected path-only env output: %q", value)
	}
	bundle := filepath.Join(env.Home, "bundle.tar.gz")
	assertOutput(invoke(t, "", "backup", bundle), "私有备份已保存", "未加密")
	assertOutput(invoke(t, "是\n", "restore", "--to", filepath.Join(env.Home, "restored"), bundle), "恢复预览", "条目数：1", "已恢复配置库：")
	diag.Reset()
	if code := Execute([]string{"rm", item.ID}, strings.NewReader("是\n"), &bytes.Buffer{}, &diag); code != 1 || !strings.Contains(diag.String(), "请先切换再删除") {
		t.Fatalf("expected localized default guard, got %d: %s", code, diag.String())
	}
	clitest.Put(t, env.SettingsPath, `{"language":"en","futureSetting":true}`)
	assertOutput(invoke(t, "", "ls"), "AVAILABILITY", "unknown", "生产环境")
}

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
	if b.Lang != i18n.SimplifiedChinese || b.CanAuthenticateSSH == nil {
		t.Fatal("全屏入口未传递默认中文设置或 SSH 前台检查")
	}
	if b.CanAuthenticateSSH() != console.CanAuthenticateSSH(os.Stdin, os.Stdout) {
		t.Fatal("全屏 SSH 资格与进程终端不一致")
	}
	a.lang = i18n.English
	a.stdin = strings.NewReader("")
	if redirected := a.tuiOptions().Backend; redirected.Lang != i18n.English || redirected.CanAuthenticateSSH() {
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
