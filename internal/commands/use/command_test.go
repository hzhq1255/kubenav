package use

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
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
	prepared, switched activation.SwitchTarget
	warned             bool
	err                error
}

func (f *switchFixture) Scope() (string, error) { return f.scope, nil }
func (f *switchFixture) PrepareSwitch(target activation.SwitchTarget) (bool, error) {
	f.prepared = target
	return true, nil
}
func (f *switchFixture) SwitchDefault(target activation.SwitchTarget) (activation.SwitchResult, error) {
	if !f.warned {
		panic("切换前应提示外部改动")
	}
	f.switched = target
	return activation.SwitchResult{}, f.err
}

func TestUsePreservesViewedTargetOnSwitchFailure(t *testing.T) {
	target := activation.ViewedTarget("id", "selected", "digest")
	for scope, title := range map[string]string{
		"global":  "Global default · Choose a context",
		"session": "Current session · Choose a context",
	} {
		t.Run(scope, func(t *testing.T) {
			f := &switchFixture{scope: scope, err: errors.New("changed")}
			cmd := New(Options{
				Runtime: f, Switcher: f,
				Choose: func(query, got string) (activation.SwitchTarget, error) {
					if query != "" || got != title {
						t.Fatalf("query=%q title=%q", query, got)
					}
					return target, nil
				},
				Adopted:  func() { f.warned = true },
				Switched: func(activation.SwitchResult) { t.Fatal("失败后不能报告成功") },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{})
			if err := cmd.Execute(); err != f.err || f.prepared != target || f.switched != target {
				t.Fatalf("未保留选择快照或切换错误：%v", err)
			}
		})
	}
}
