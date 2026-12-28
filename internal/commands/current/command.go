package current

import (
	"fmt"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/spf13/cobra"
)

const Name = "current"

type Options struct {
	Reader interface {
		Current(string) (activation.Current, error)
		Effective(string) (activation.Current, error)
	}
	Out  io.Writer
	Lang locale.Language
}

type currentOutput string

const (
	currentDetails    currentOutput = ""
	currentPrompt     currentOutput = "prompt"
	currentConfigName currentOutput = "get-config-name"
	currentContext    currentOutput = "get-context"
	currentUser       currentOutput = "get-user"
	currentCluster    currentOutput = "get-cluster"
	currentNamespace  currentOutput = "get-namespace"
)

var currentFields = [...]struct {
	mode currentOutput
	help string
}{
	{currentConfigName, "Print only the effective config name"},
	{currentContext, "Print only the effective context name"},
	{currentUser, "Print only the kubeconfig user name"},
	{currentCluster, "Print only the kubeconfig cluster name"},
	{currentNamespace, "Print only the effective namespace"},
}

// IsShellField 仅识别可跳过语言偏好的原始单参数形式。
func IsShellField(arg string) bool {
	if arg == "--prompt" {
		return true
	}
	for _, field := range currentFields {
		if arg == "--"+string(field.mode) {
			return true
		}
	}
	return false
}

func New(a Options) *cobra.Command {
	cmd := &cobra.Command{Use: Name, Short: "Show the effective kubeconfig"}
	output := cmd.Flags().StringP("output", "o", "", "Output format: json or yaml")
	prompt := cmd.Flags().Bool("prompt", false, "")
	_ = cmd.Flags().MarkHidden("prompt")
	for _, field := range currentFields {
		cmd.Flags().Bool(string(field.mode), false, field.help)
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 || cmd.Flags().NFlag() > 1 {
			return cli.ErrSyntax
		}
		if cmd.Flags().Changed("output") {
			format, err := cli.ParseOutput(*output)
			if err != nil || format == cli.Table {
				return cli.ErrSyntax
			}
			return a.currentMachine(format)
		}
		if *prompt {
			return a.current(currentPrompt)
		}
		for _, field := range currentFields {
			if selected, _ := cmd.Flags().GetBool(string(field.mode)); selected {
				return a.current(field.mode)
			}
		}
		if cmd.Flags().NFlag() != 0 {
			return cli.ErrSyntax
		}
		return a.current(currentDetails)
	}
	return cmd
}

func (a Options) currentMachine(format protocol.Format) error {
	env := os.Getenv("KUBECONFIG")
	cur, err := a.Reader.Current(env)
	if err != nil {
		return err
	}
	return protocol.Write(a.Out, protocol.ProjectCurrent(cur), format)
}

func (a Options) current(mode currentOutput) error {
	read := a.Reader.Effective
	if mode == currentDetails {
		read = a.Reader.Current
	}
	active, err := read(os.Getenv("KUBECONFIG"))
	if err != nil {
		return err
	}
	details := active.Details
	name := details.Context
	if active.Managed != nil {
		name = active.Managed.Name
	}
	if mode == currentPrompt {
		fmt.Fprintf(a.Out, "%s\n%s\n%s\n", presentation.Display(name), presentation.Display(details.Context), presentation.Display(details.Namespace))
		return nil
	}
	if mode != currentDetails {
		var value string
		switch mode {
		case currentConfigName:
			value = name
		case currentContext:
			value = details.Context
		case currentUser:
			value = details.User
		case currentCluster:
			value = details.Cluster
		case currentNamespace:
			value = details.Namespace
			if value == "" {
				value = "default"
			}
		}
		_, err := fmt.Fprintln(a.Out, presentation.Display(value))
		return err
	}
	a.writeCurrentDetails(active)
	return nil
}

func (a Options) writeCurrentDetails(active activation.Current) {
	title, groups := interaction.CurrentDetailFields(a.Lang, active, active.GlobalID(), os.Getenv("KUBECONFIG") != "")
	ui := view.New(a.Out, a.Lang)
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
