package terminal

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// shortcutEnv 只为 zsh 快捷入口解析环境操作。选择结果走 stdout，菜单和诊断走 stderr。
func (a app) shortcutEnv(args []string) error {
	if len(args) == 0 {
		return cli.ErrSyntax
	}
	op, args := args[0], args[1:]
	switch op {
	case "help":
		if len(args) != 0 {
			return cli.ErrSyntax
		}
		u := view.New(a.out, a.lang)
		u.Heading(a.lang.Text("Zsh shortcut only"))
		writeHelpLine(u, presentation.Indent, "-e, --env [NAME|ID]", a.lang.Text("Set KUBECONFIG in this shell (shared file)"))
		writeHelpLine(u, presentation.Indent, "--unset", a.lang.Text("Clear KUBECONFIG in this shell"))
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
	scope, err := a.runtime.Scope()
	if err != nil {
		return err
	}
	if scope != "global" {
		return errors.New("exit shell or run before changing KUBECONFIG")
	}
	if op == "unset" {
		return nil
	}
	target, err := a.chooseTarget(strings.Join(args, ""), "Current terminal · Choose a context")
	if err != nil {
		return err
	}
	path := a.directory.ConfigPath(target.ID)
	if strings.ContainsAny(path, ":\r\n") {
		return errors.New("managed path cannot be represented as one KUBECONFIG entry")
	}
	if _, err := a.environment.PrepareSwitch(target); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, path)
	return err
}

func (a app) warnAdopted() {
	view.New(a.console.out, a.lang).Note(a.lang.Text("Config changed; switching will use the current file."), presentation.Warning)
}

func (a app) switched(entry activation.SwitchResult) {
	label := "Switched global default"
	if a.local {
		label = "Switched session"
	}
	view.New(a.out, a.lang).Result(label, entry.Name+" ("+entry.ID+")", presentation.Success)
	if notice := a.switchNotice(entry.ID, entry.RelativeReferences); notice != "" {
		view.New(a.console.out, a.lang).Note(notice, presentation.Warning)
	}
}

func (a app) switchNotice(id string, relative kube.RelativeReferences) string {
	return interaction.SwitchNotice(a.lang, a.local, a.directory, a.environment, id, relative)
}

func (a app) writeCurrentDetails(active activation.Current) {
	title, groups := interaction.CurrentDetailFields(a.lang, active, active.GlobalID(), os.Getenv("KUBECONFIG") != "")
	ui := view.New(a.out, a.lang)
	if ui.Sized && ui.Width < presentation.Narrow {
		scope, refs, sources := groups[0], groups[1], groups[2]
		// 按加载优先级完整列出路径，实际各引用仍标明它来自哪一项。
		paths, origins := sources[:len(active.Sources)], sources[len(active.Sources):]
		for i, origin := range origins {
			for _, path := range paths {
				if path.Value != "" && origin.Value == path.Value {
					origins[i].Value = path.Label
					break
				}
			}
		}
		// 标题仍显示实际 context；长路径之后保留当前条目、作用域和命名空间。
		ui.DetailWithLeadingVerbatimValues(title, len(paths), sources, scope, refs)
		return
	}
	ui.Detail(title, groups...)
}
