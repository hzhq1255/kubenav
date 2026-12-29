package commands

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	importcmd "github.com/hzhq1255/kubenav/internal/commands/import"
	"github.com/hzhq1255/kubenav/internal/commands/restore"
	"github.com/hzhq1255/kubenav/internal/commands/rm"
	"github.com/hzhq1255/kubenav/internal/commands/zsh"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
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

func TestCLIViewsAtTerminalWidths(t *testing.T) {
	clitest.AllowColor(t)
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
					draw  func(*clitest.Screen)
					wants []string
				}{
					{"show", func(out *clitest.Screen) {
						view.New(out, lang).Detail(entry.Name, interaction.EntryDetails(lang, entry, id, path)...)
					}, []string{entry.Name, id, path, server, lang.Text("Config problem"), lang.Text("exec authentication program"), lang.Text("available"), "v1.35.0"}},
					{"current", func(out *clitest.Screen) {
						title, fields := interaction.CurrentDetailFields(lang, activation.Current{
							Details:       kube.Details{Context: "研发", Cluster: "edge", Server: server, Namespace: "default", NamespaceImplicit: true},
							Sources:       []string{path, "/fallback"},
							ContextSource: path, ClusterSource: "/fallback",
							Managed: &model.Entry{ID: id, Name: "当前条目", Context: "研发",
								Probe: model.Probe{Status: kube.Available, Version: "v1.35.0", Time: time.Unix(0, 0).UTC()}},
						}, id, true)
						view.New(out, lang).Detail(title, fields...)
					}, []string{id, path, "/fallback", "KUBECONFIG", lang.Text("Managed entry"), lang.Text("default (implicit)"), lang.Text("Cluster from"), lang.Text("Last probe"), lang.Text("available"), "v1.35.0"}},
					{"kn", func(out *clitest.Screen) {
						if err := (zsh.Options{Out: out, Lang: lang}).Shortcut([]string{"help"}); err != nil {
							t.Fatal(err)
						}
					}, []string{lang.Text("Zsh shortcut only"), "--env", "--unset", "KUBECONFIG"}},
					{"help", func(out *clitest.Screen) { writeRootHelp(out, lang, (app{}).cobraRoot()) },
						[]string{lang.Text("Common examples"), lang.Text("Switch and inspect"), lang.Text("Manage and verify entries"),
							lang.Text("Library and terminal"), "kubenav import [FILE]", "--no-edit", "--get-context", "$XDG_CONFIG_HOME/kswitch/config.json"}},
					{"import", func(out *clitest.Screen) {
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
					{"restore", func(out *clitest.Screen) {
						cmd := restore.New(restore.Options{
							Restorer: layoutRestore{backup.RestorePreview{Target: path, Count: 2, Dependencies: map[string]int{"exec authentication program": 2}}},
							Lang:     lang, ErrOut: out, Out: io.Discard, Confirm: func(string) error { return nil },
						})
						cmd.SetArgs([]string{"archive"})
						if err := cmd.Execute(); err != nil {
							t.Error(err)
						}
					}, []string{path, lang.Text("Target library"), lang.Text("Entries"), lang.Text("exec authentication program"), "KUBECONFIG"}},
					{"rm", func(out *clitest.Screen) {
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
						out := &clitest.Screen{Width: width}
						test.draw(out)
						styled := out.String()
						plain := clitest.Plain(styled)
						if styled == plain {
							t.Error("彩色终端没有标题或语义样式")
						}
						for _, line := range strings.Split(plain, "\n") {
							if render.Width(line) > width || strings.HasSuffix(line, " ") || strings.ContainsAny(line, "┌│\t") {
								t.Errorf("行 %q 不符合 %d 字格布局", line, width)
							}
						}
						for _, want := range test.wants {
							if !strings.Contains(clitest.WithoutWhitespace(plain), clitest.WithoutWhitespace(want)) {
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

type repairerFunc func(context.Context, string, string) (importing.RepairPlan, error)

func (f repairerFunc) PlanRepair(ctx context.Context, id, path string) (importing.RepairPlan, error) {
	return f(ctx, id, path)
}

type terminalRepairPlan struct {
	preview importing.RepairPreview
	commit  func() error
}

func (p terminalRepairPlan) Preview() importing.RepairPreview { return p.preview }

func (p terminalRepairPlan) Commit() error { return p.commit() }

func TestRepairPreviewTerminalWidths(t *testing.T) {
	clitest.AllowColor(t)
	preview := importing.RepairPreview{Name: commandtest.RepairName, ID: strings.Repeat("abcdef", 15), Context: "原上下文",
		Server: "https://example.invalid:6443", Fault: importing.RepairInvalidReferences,
		BackupPath: "/" + strings.Repeat("研发e\u0301", 20) + "/original.yaml", AffectsShared: true, ClearsProbe: true}
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				draw := func() string {
					diag := &clitest.Screen{Width: width}
					a := app{lang: lang, console: console.Console{Lang: lang, Out: diag, In: bufio.NewReader(strings.NewReader(""))},
						repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
							return terminalRepairPlan{preview: preview, commit: func() error { t.Fatal("empty input committed"); return nil }}, nil
						})}
					if err := a.executeCobra([]string{"repair", preview.ID, "--from", "candidate.yaml"}); !errors.Is(err, interaction.ErrCancelled) {
						t.Fatal(err)
					}
					return diag.String()
				}
				styled := draw()
				plain := clitest.Plain(styled)
				if styled == plain {
					t.Fatal("expected existing semantic styles")
				}
				for _, line := range strings.Split(plain, "\n") {
					if render.Width(line) > width {
						t.Errorf("line exceeds %d columns: %q", width, line)
					}
				}
				for _, want := range []string{preview.Name, preview.ID, preview.BackupPath, preview.Context, lang.Text("Invalid kubeconfig references"),
					lang.Text("Namespace") + lang.Text(":") + "—", lang.Text(interaction.RepairRescueWarning)} {
					if !strings.Contains(clitest.WithoutWhitespace(plain), clitest.WithoutWhitespace(want)) {
						t.Errorf("preview lost %q:\n%s", want, plain)
					}
				}
				t.Setenv("NO_COLOR", "")
				if got := draw(); got != plain {
					t.Fatalf("NO_COLOR changed preview text:\n%s", got)
				}
			})
		}
	}
	t.Setenv("TERM", "dumb")
	var buf bytes.Buffer
	u := view.New(&buf, locale.English)
	u.Fields(presentation.Indent, interaction.RepairFields(locale.English, preview)...)
	if !strings.Contains(buf.String(), "Namespace: -") || !strings.Contains(buf.String(), preview.BackupPath) {
		t.Error("dumb/non-TTY output did not preserve the placeholder and full path")
	}
}

func TestRepairErrorsAreRedacted(t *testing.T) {
	for _, stage := range []string{"preview", "commit"} {
		t.Run(stage, func(t *testing.T) {
			var diag bytes.Buffer
			secretErr := errors.New("synthetic-error-secret\x1b[31m")
			a := app{console: console.Console{Out: &diag, In: bufio.NewReader(strings.NewReader("y\n"))},
				repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
					if stage == "preview" {
						return nil, secretErr
					}
					return terminalRepairPlan{commit: func() error { return secretErr }}, nil
				})}
			err := a.executeCobra([]string{"repair", "id", "--from", "source"})
			if !errors.Is(err, secretErr) || !strings.Contains(err.Error(), "cannot "+stage+" repair") {
				t.Fatal("repair failure did not preserve the cause and safe stage")
			}
			commandtest.AssertRepairRedacted(t, diag.String()+err.Error()+locale.SimplifiedChinese.Localize(err).Error())
		})
	}
}
