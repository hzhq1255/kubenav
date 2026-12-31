package zsh

import (
	"fmt"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

type Options struct {
	Scope         func() (string, error)
	Choose        func(query, title string) (activation.SwitchTarget, error)
	ConfigPath    func(string) string
	PrepareSwitch func(activation.SwitchTarget) (bool, error)
	Out           io.Writer
	Lang          i18n.Language
}

// Shortcut 只为 zsh 快捷入口解析环境操作。选择结果走 stdout，菜单和诊断走 stderr。
func (o Options) Shortcut(args []string) error {
	if len(args) == 0 {
		return cli.ErrSyntax
	}
	op, args := args[0], args[1:]
	switch op {
	case "help":
		if len(args) != 0 {
			return cli.ErrSyntax
		}
		u := output.New(o.Out, nil, o.Lang).Result()
		u.ReportHeading(o.Lang.Text("Zsh shortcut only"))
		u.HelpLine(presentation.Indent, "-e, --env [NAME|ID]", o.Lang.Text("Set KUBECONFIG in this shell (shared file)"))
		u.HelpLine(presentation.Indent, "--unset", o.Lang.Text("Clear KUBECONFIG in this shell"))
		return nil
	case "unset":
		if len(args) != 0 {
			return cli.ErrSyntax
		}
	case "select":
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		} else if len(args) > 0 && strings.HasPrefix(args[0], "-") {
			return cli.ErrSyntax
		}
		if len(args) > 1 {
			return cli.ErrSyntax
		}
	default:
		return cli.ErrSyntax
	}
	scope, err := o.Scope()
	if err != nil {
		return err
	}
	if scope != "global" {
		return errs.New("exit shell or run before changing KUBECONFIG")
	}
	if op == "unset" {
		return nil
	}
	target, err := o.Choose(strings.Join(args, ""), "Current terminal · Choose a context")
	if err != nil {
		return err
	}
	path := o.ConfigPath(target.ID)
	if strings.ContainsAny(path, ":\r\n") {
		return errs.New("managed path cannot be represented as one KUBECONFIG entry")
	}
	if _, err := o.PrepareSwitch(target); err != nil {
		return err
	}
	_, err = fmt.Fprintln(o.Out, path)
	return err
}
