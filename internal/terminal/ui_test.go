package terminal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/commands/import"
	"github.com/hzhq1255/kubenav/internal/commands/restore"
	"github.com/hzhq1255/kubenav/internal/commands/rm"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

type layoutImport struct{ items []importing.ImportItem }

func (p layoutImport) PlanImport(importing.ImportDraft, bool) (importing.ImportPlan, []model.Metadata, error) {
	return p, nil, nil
}
func (p layoutImport) Items() []importing.ImportItem         { return p.items }
func (layoutImport) HasChanges() bool                        { return true }
func (layoutImport) EditNew(int, model.Metadata) error       { panic("布局测试不应编辑") }
func (layoutImport) Commit() (importing.ImportResult, error) { panic("取消后不应提交") }

type layoutRemoval struct{ preview activation.RemovalPreview }

func (p layoutRemoval) PlanRemoval(string, string) (activation.RemovalPlan, error) { return p, nil }
func (p layoutRemoval) Preview() activation.RemovalPreview                         { return p.preview }
func (p layoutRemoval) Commit() error                                              { return nil }

type layoutRestore struct{ preview backup.RestorePreview }

func (r layoutRestore) Restore(_, _ string, confirm func(backup.RestorePreview) error) (string, error) {
	return r.preview.Target, confirm(r.preview)
}

type layoutTTY struct {
	fakeTTY
	width int
}

func (t *layoutTTY) TerminalWidth() int { return t.width }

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
	entry := environment.Item{
		Entry: model.Entry{ID: id, Name: "测试e\u0301[red]", Group: "研发", Tags: []string{"蓝色"}, Context: "原上下文",
			Source: model.Source{Kind: "file", Locator: path},
			Probe:  model.Probe{Status: kube.Available, Time: time.Unix(0, 0).UTC(), Version: "v1.35.0"}},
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
						view.New(out, lang).Detail(entry.Name, interaction.EntryDetails(lang, entry, id, path)...)
					}, []string{entry.Name, id, path, server, lang.Text("Config problem"), lang.Text("exec authentication program"), lang.Text("available"), "v1.35.0"}},
					{"current", func(out *layoutTTY) {
						title, fields := interaction.CurrentDetailFields(lang, activation.Current{
							Details:       kube.Details{Context: "研发", Cluster: "edge", Server: server, Namespace: "default", NamespaceImplicit: true},
							Sources:       []string{path, "/fallback"},
							ContextSource: path, ClusterSource: "/fallback",
							Managed: &model.Entry{ID: id, Name: "当前条目", Context: "研发",
								Probe: model.Probe{Status: kube.Available, Version: "v1.35.0", Time: time.Unix(0, 0).UTC()}},
						}, id, true)
						view.New(out, lang).Detail(title, fields...)
					}, []string{id, path, "/fallback", "KUBECONFIG", lang.Text("Managed entry"), lang.Text("default (implicit)"), lang.Text("Cluster from"), lang.Text("Last probe"), lang.Text("available"), "v1.35.0"}},
					{"probe", func(out *layoutTTY) {
						app{out: out, lang: lang}.writeProbeResults([]interaction.ProbeRow{
							{Name: "测试e\u0301", ID: "id-01", Result: kube.Result{Status: kube.Available,
								Identity: kube.Authentication, Version: "v1.35.0", ReviewAttempts: []kube.ReviewAttempt{
									{Version: "v1", HTTPStatus: 404}, {Version: "v1beta1", HTTPStatus: 401},
								}}},
							{Name: "测试e\u0301", ID: "id-02", Err: errors.New("selected entry no longer exists")},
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
						items := []importing.ImportItem{{Metadata: entry.Metadata(), Context: entry.Context, Server: server,
							Action: importing.ImportRefresh, Reason: importing.ImportKeepMetadata, ExistingID: id, Dependencies: entry.Dependencies,
							Refresh: importing.RefreshDiff{Source: entry.Source, ClearsHistory: true,
								After: importing.RefreshConfig{Server: server, Namespace: "default", NamespaceImplicit: true}}}}
						cmd := importcmd.New(importcmd.Options{
							Planner: layoutImport{items}, Lang: lang, ErrOut: out,
							Collect: func(importing.ImportSource, model.Metadata, []string, bool) (importing.ImportDraft, []importing.ImportProblem, error) {
								return nil, []importing.ImportProblem{{Source: "/invalid", Context: "broken", Err: errors.New("invalid config")}}, nil
							},
							Confirm: func(string) error { return interaction.ErrCancelled },
						})
						cmd.SilenceErrors, cmd.SilenceUsage = true, true
						cmd.SetArgs([]string{"--refresh", "--no-edit", path})
						if err := cmd.Execute(); err != interaction.ErrCancelled {
							t.Errorf("预览后取消：%v", err)
						}
					}, []string{path, id, server, lang.Text("refresh"), lang.Text("Invalid"), lang.Text("Refreshing clears the previous probe result."),
						lang.Text("default (implicit)"), lang.Text("Namespace before") + lang.Text(":") + "—", "broken"}},
					{"restore", func(out *layoutTTY) {
						cmd := restore.New(restore.Options{
							Restorer: layoutRestore{backup.RestorePreview{Target: path, Count: 2, Dependencies: map[string]int{"exec authentication program": 2}}},
							Lang:     lang, ErrOut: out, Out: io.Discard, Confirm: func(string) error { return nil },
						})
						cmd.SetArgs([]string{"archive"})
						if err := cmd.Execute(); err != nil {
							t.Error(err)
						}
					}, []string{path, lang.Text("Target library"), lang.Text("Entries"), lang.Text("exec authentication program"), "KUBECONFIG"}},
					{"rm", func(out *layoutTTY) {
						preview := activation.RemovalPreview{Entry: entry.Entry, Server: server, Path: path,
							References: []activation.Reference{{Path: "/alias"}, {Path: "/unreadable", Err: errors.New("unreadable")}}}
						cmd := rm.New(rm.Options{
							Planner: layoutRemoval{preview}, Choose: func(string) (environment.Item, error) { return entry, nil },
							Lang: lang, ErrOut: out, Out: io.Discard, Confirm: func(string) error { return nil },
						})
						cmd.SetArgs([]string{entry.Name})
						if err := cmd.Execute(); err != nil {
							t.Error(err)
						}
					}, []string{id, path, lang.Text("Delete entry"), lang.Text("Could not check KUBECONFIG path"), "/unreadable", "/alias"}},
				} {
					t.Run(test.name, func(t *testing.T) {
						out := &layoutTTY{width: width}
						test.draw(out)
						styled := out.String()
						plain := view.StripStyle(styled)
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
	entry := func() model.Entry { return entries(t, env.store)[0] }
	confirmOut := &layoutTTY{width: 60}
	out.Reset()
	if code := Execute([]string{"import", "--no-edit", path}, strings.NewReader(""), &out, confirmOut); code != 2 ||
		out.Len() != 0 || !strings.Contains(confirmOut.String(), "\x1b[1m") ||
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
