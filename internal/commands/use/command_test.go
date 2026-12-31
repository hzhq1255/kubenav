package use

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestUseRejectsExtraArgsBeforeScopeAndSelection(t *testing.T) {
	// 参数错误必须在访问任何运行时依赖之前返回。
	cmd := New(Options{})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"first", "second"})
	if err := cmd.Execute(); err != cli.ErrSyntax {
		t.Fatalf("多余参数应返回语法错误，实际为 %v", err)
	}
}

type switchFixture struct {
	scope              string
	relative           kube.RelativeReferences
	prepared, switched activation.SwitchTarget
	warnings           bytes.Buffer
	err                error
}

func (f *switchFixture) Scope() (string, error) { return f.scope, nil }
func (f *switchFixture) PrepareSwitch(target activation.SwitchTarget) (bool, error) {
	f.prepared = target
	return true, nil
}
func (f *switchFixture) SwitchDefault(target activation.SwitchTarget) (activation.SwitchResult, error) {
	if f.warnings.String() != "Config changed; switching will use the current file.\n" {
		panic("切换前应提示外部改动")
	}
	f.switched = target
	return activation.SwitchResult{Entry: model.Entry{Name: "actual", ID: "id"}, RelativeReferences: f.relative, ServerOrigin: "https://api.invalid:6443", Namespace: "default", NamespaceImplicit: true}, f.err
}

type switchScreen struct{ bytes.Buffer }

func (*switchScreen) TerminalWidth() int { return 60 }

func TestTerminalShowsCommittedEndpoint(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	for _, local := range []bool{true, false} {
		var out switchScreen
		f := &switchFixture{scope: "global"}
		if local {
			f.scope = "session"
		}
		cmd := New(Options{Runtime: f, Switcher: f, Local: local, Output: output.New(&out, &f.warnings, i18n.English),
			Choose: func(string, string) (activation.SwitchTarget, error) { return activation.SwitchTarget{ID: "id"}, nil },
			Notice: func(string, kube.RelativeReferences) string { return "" }})
		cmd.SetArgs([]string{"actual"})
		if err := cmd.Execute(); err != nil || !strings.Contains(out.String(), "actual (id)") || !strings.Contains(out.String(), "https://api.invalid:6443") || !strings.Contains(out.String(), "default (implicit)") {
			t.Fatalf("%v: %s", err, out.String())
		}
	}
}

func TestUseReportsCommittedTargetBeforeNotice(t *testing.T) {
	for scope, label := range map[string]string{"global": "Switched global default", "session": "Switched session"} {
		for _, refs := range []kube.RelativeReferences{kube.NoRelativeReferences, kube.DirectoryRelative, kube.ParentRelative} {
			var out bytes.Buffer
			f := &switchFixture{scope: scope, relative: refs}
			want := label + ": actual (id)\n"
			cmd := New(Options{
				Runtime: f, Switcher: f, Local: scope != "global", Output: output.New(&out, &f.warnings, i18n.English),
				Choose: func(string, string) (activation.SwitchTarget, error) {
					return activation.ViewedTarget("id", "selected", "digest"), nil
				},
				Notice: func(id string, relative kube.RelativeReferences) string {
					if id != "id" || relative != refs || out.String() != want {
						t.Fatalf("scope=%s id=%q relative=%v want=%v output=%q", scope, id, relative, refs, out.String())
					}
					return "notice"
				},
			})
			cmd.SetArgs([]string{"selected"})
			if err := cmd.Execute(); err != nil || out.String() != want ||
				f.warnings.String() != "Config changed; switching will use the current file.\nnotice\n" {
				t.Fatalf("scope=%s err=%v output=%q warnings=%q", scope, err, out.String(), f.warnings.String())
			}
		}
	}
}

func TestUsePreservesViewedTargetOnSwitchFailure(t *testing.T) {
	target := activation.ViewedTarget("id", "selected", "digest")
	for scope, title := range map[string]string{
		"global":  "Global default · Choose a context",
		"session": "Current session · Choose a context",
	} {
		t.Run(scope, func(t *testing.T) {
			f := &switchFixture{scope: scope, err: errors.New("changed")}
			var out bytes.Buffer
			cmd := New(Options{
				Runtime: f, Switcher: f,
				Choose: func(query, got string) (activation.SwitchTarget, error) {
					if query != "" || got != title {
						t.Fatalf("query=%q title=%q", query, got)
					}
					return target, nil
				},
				Output: output.New(&out, &f.warnings, i18n.English), Local: scope != "global",
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{})
			if err := cmd.Execute(); err != f.err || f.prepared != target || f.switched != target || out.Len() != 0 {
				t.Fatalf("未保留选择快照或切换错误：%v", err)
			}
		})
	}
}
