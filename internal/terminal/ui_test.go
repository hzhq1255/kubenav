package terminal

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/commands/transfer"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
	"github.com/hzhq1255/kubenav/internal/terminal/render"
)

type layoutTTY struct {
	fakeTTY
	width int
}

func (t *layoutTTY) terminalWidth() int { return t.width }

func withoutWhitespace(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
}

func TestCLIViewsAtTerminalWidths(t *testing.T) {
	allowTerminalColor(t)
	id := strings.Repeat("abcdef", 15)
	path := "/configs/" + strings.Repeat("命名e\u0301", 25) + ".yaml"
	server := "https://" + strings.Repeat("test.", 20) + "example.invalid:6443"
	entry := directory.Item{
		Entry: catalog.Entry{ID: id, Name: "测试e\u0301[red]", Group: "研发", Tags: []string{"蓝色"}, Context: "原上下文",
			Source: catalog.Source{Kind: "file", Locator: path},
			Probe:  catalog.Probe{Status: kube.Available, Time: time.Unix(0, 0).UTC(), Version: "v1.35.0"}},
		Server: server, Cluster: "edge", Dependencies: []string{"exec authentication program"},
		ConfigProblem: errors.New("invalid config"),
	}
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				for _, test := range []struct {
					name  string
					draw  func(*layoutTTY)
					wants []string
				}{
					{"show", func(out *layoutTTY) {
						newCLIUI(out, lang).detail(entry.Name, entryDetails(lang, entry, id, path)...)
					}, []string{entry.Name, id, path, server, lang.Text("Config problem"), lang.Text("exec authentication program"), lang.Text("available"), "v1.35.0"}},
					{"current", func(out *layoutTTY) {
						title, fields := currentDetailFields(lang, activation.Current{
							Details:       kube.Details{Context: "研发", Cluster: "edge", Server: server, Namespace: "default", NamespaceImplicit: true},
							Sources:       []string{path, "/fallback"},
							ContextSource: path, ClusterSource: "/fallback",
							Managed: &catalog.Entry{ID: id, Name: "当前条目", Context: "研发",
								Probe: catalog.Probe{Status: kube.Available, Version: "v1.35.0", Time: time.Unix(0, 0).UTC()}},
						}, id, true)
						newCLIUI(out, lang).detail(title, fields...)
					}, []string{id, path, "/fallback", "KUBECONFIG", lang.Text("Managed entry"), lang.Text("default (implicit)"), lang.Text("Cluster from"), lang.Text("Last probe"), lang.Text("available"), "v1.35.0"}},
					{"probe", func(out *layoutTTY) {
						app{out: out, lang: lang}.writeProbeResults([]probeRow{
							{name: "测试e\u0301", id: "id-01", result: kube.Result{Status: kube.Available,
								Identity: kube.Authentication, Version: "v1.35.0", ReviewAttempts: []kube.ReviewAttempt{
									{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: 401},
								}}},
							{name: "测试e\u0301", id: "id-02", err: errors.New("selected entry no longer exists")},
						})
					}, []string{"id-01", "id-02", lang.Text("Service"), lang.Text("available"), "v1.35.0",
						lang.Text("identity authentication failed"), "v1:404 → v1beta1:401", lang.Text("selected entry no longer exists")}},
					{"kn", func(out *layoutTTY) {
						if err := (app{out: out, lang: lang}).shortcutEnv([]string{"help"}); err != nil {
							t.Fatal(err)
						}
					}, []string{lang.Text("Zsh shortcut only"), "--env", "--unset", "KUBECONFIG"}},
					{"help", func(out *layoutTTY) { writeCLIHelp(out, lang, (app{}).cobraRoot()) },
						[]string{lang.Text("Common examples"), lang.Text("Switch and inspect"), lang.Text("Manage and verify entries"),
							lang.Text("Library and terminal"), "kubenav import [FILE]", "--no-edit", "--get-context", "$XDG_CONFIG_HOME/kswitch/config.json"}},
					{"import", func(out *layoutTTY) {
						writeCLIImportPreview(newCLIUI(out, lang), importconfig.ImportSource{Kind: importconfig.LocalFile, Locator: path},
							[]importconfig.ImportItem{{Metadata: entry.Metadata(), Context: entry.Context, Server: server,
								Action: catalog.ImportRefresh, Reason: catalog.ImportKeepMetadata, ExistingID: id, Dependencies: entry.Dependencies,
								Refresh: importconfig.RefreshDiff{Source: entry.Source, ClearsHistory: true,
									After: importconfig.RefreshConfig{Server: server, Namespace: "default", NamespaceImplicit: true}}}},
							[]importconfig.ImportProblem{{Source: "/invalid", Context: "broken", Err: errors.New("invalid config")}})
					}, []string{path, id, server, lang.Text("refresh"), lang.Text("Invalid"), lang.Text("Refreshing clears the previous probe result."),
						lang.Text("default (implicit)"), lang.Text("Namespace before") + lang.Text(":") + "—", "broken"}},
					{"restore", func(out *layoutTTY) {
						writeCLIRestorePreview(newCLIUI(out, lang), transfer.RestorePreview{Target: path, Count: 2, Dependencies: map[string]int{"exec authentication program": 2}})
					}, []string{path, lang.Text("Target library"), lang.Text("Entries"), lang.Text("exec authentication program"), "KUBECONFIG"}},
					{"rm", func(out *layoutTTY) {
						writeCLIRemovalPreview(newCLIUI(out, lang), activation.RemovalPreview{Entry: entry.Entry, Server: server, Path: path,
							References: []activation.Reference{{Path: "/alias"}, {Path: "/unreadable", Err: errors.New("unreadable")}}}, true)
					}, []string{id, path, lang.Text("Delete entry"), lang.Text("Could not check KUBECONFIG path"), "/unreadable", "/alias"}},
				} {
					t.Run(test.name, func(t *testing.T) {
						out := &layoutTTY{width: width}
						test.draw(out)
						styled := out.String()
						plain := stripUIStyle(styled)
						if styled == plain {
							t.Error("彩色终端没有标题或语义样式")
						}
						for _, line := range strings.Split(plain, "\n") {
							if render.Width(line) > width || strings.HasSuffix(line, " ") || strings.ContainsAny(line, "┌│\t") {
								t.Errorf("行 %q 不符合 %d 字格布局", line, width)
							}
						}
						for _, want := range test.wants {
							if !strings.Contains(withoutWhitespace(plain), withoutWhitespace(want)) {
								t.Errorf("缺少 %q：\n%s", want, plain)
							}
						}
						for _, noColor := range []string{"", "1"} {
							t.Run("NO_COLOR="+noColor, func(t *testing.T) {
								t.Setenv("NO_COLOR", noColor)
								out.Reset()
								test.draw(out)
								if got := out.String(); got != plain {
									t.Errorf("关闭颜色改变了文本：\n%s\n预期：\n%s", got, plain)
								}
							})
						}
					})
				}
			})
		}
	}
}

func TestCLIEmptyListAndFlowRouting(t *testing.T) {
	env := isolate(t)
	allowTerminalColor(t)
	const pathName = "source.yaml"
	var out, stderr bytes.Buffer
	if code := Execute([]string{"ls"}, strings.NewReader(""), &out, &stderr); code != 0 ||
		!strings.Contains(out.String(), "library is empty") || !strings.Contains(out.String(), "kubenav import") || stderr.Len() != 0 {
		t.Fatalf("空库：code=%d out=%q stderr=%q", code, &out, &stderr)
	}
	path := filepath.Join(env.home, pathName)
	put(t, path, config("https://example.invalid", "fixture-secret"))
	entry := func() catalog.Entry { return entries(t, env.store)[0] }
	confirmOut := &layoutTTY{width: 60}
	out.Reset()
	if code := Execute([]string{"import", "--no-edit", path}, strings.NewReader(""), &out, confirmOut); code != 2 ||
		out.Len() != 0 || !strings.Contains(confirmOut.String(), sgrBold) ||
		!strings.Contains(confirmOut.String(), "[y/N]") || !strings.Contains(confirmOut.String(), "cancelled") ||
		strings.Contains(confirmOut.String(), "fixture-secret") || len(entries(t, env.store)) != 0 {
		t.Fatalf("确认须分流，EOF 取消且无写入：%d %q %q", code, &out, confirmOut)
	}
	invoke(t, "y", "import", "--no-edit", path)
	if got := invoke(t, "", "ls", "missing"); !strings.Contains(got, "No matching contexts") ||
		strings.Contains(got, "library is empty") || strings.Contains(got, "AVAILABILITY") {
		t.Fatalf("零匹配不是空库，也不应留表头：%q", got)
	}
	t.Setenv("TERM", "dumb")
	flat := &layoutTTY{width: 60}
	if code := Execute([]string{"ls"}, strings.NewReader(""), flat, &stderr); code != 0 ||
		strings.ContainsAny(flat.String(), "\x1b─…") || !strings.Contains(flat.String(), "-----") {
		t.Fatalf("TERM=dumb 无终端控制，仅使用 ASCII 装饰：%d %q", code, flat)
	}
	t.Setenv("TERM", "xterm-256color")
	out.Reset()
	stderr.Reset()
	if code := Execute([]string{"edit", entry().ID}, strings.NewReader("\n\n\n\ny\n"), &out, &stderr); code != 0 ||
		!strings.Contains(out.String(), "No changes to management info.") || strings.Contains(out.String(), "saved") ||
		!strings.Contains(stderr.String(), "Edit preview") || strings.Contains(stderr.String(), "\x1b") || entry().Name != "source" {
		t.Fatalf("无改动的编辑反馈：%d %q %q", code, &out, &stderr)
	}
}
