package commands

import (
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/commands/use"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func commandDescription(lang i18n.Language, cmd *cobra.Command) string {
	description := lang.Text(cmd.Short)
	switch cmd.Name() {
	case use.Name:
		return description + lang.Text(". Try full ID, then name, then fuzzy search (including tags). Choose among multiple matches.")
	case "run", "path":
		return description + lang.Text(". Targets must be a full ID or a unique exact name (case-sensitive).")
	case "show", "probe":
		return description + lang.Text(". Fuzzy search is available except for JSON or YAML, which require a full ID or a unique exact name (case-sensitive).")
	}
	return description
}

// 帮助写入错误传回分派层，退出时沿用原有帮助状态。
type helpWriteError struct{ error }

func (e helpWriteError) Unwrap() error { return e.error }

func helpResult(op output.Operation) error {
	if err := op.Err(); err != nil {
		return helpWriteError{err}
	}
	return nil
}

func writeCommandHelp(out io.Writer, lang i18n.Language, cmd *cobra.Command) error {
	u := output.New(out, nil, lang).Result()
	u.ReportHeading("kubenav " + cmd.Use)
	if cmd.Short != "" {
		u.Write(presentation.Indent, presentation.Indent, commandDescription(lang, cmd), presentation.Plain, true)
	}
	if cmd.Name() == "ls" {
		for _, note := range []string{"* = global default", "Availability is based on probes from the past 24 hours.", "Use kubenav show NAME|ID for saved details or kubenav probe NAME|ID to probe again."} {
			u.Write(presentation.Indent, presentation.Indent, lang.Text(note), presentation.Plain, true)
		}
	}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		usage := lang.Text(f.Usage)
		if f.Name == "help" {
			usage = lang.Text("Show this help")
		}
		u.HelpLine(presentation.Indent, strings.Join(flagNames(f), ", "), usage)
	})
	return helpResult(u)
}

func writeRootHelp(out io.Writer, lang i18n.Language, root *cobra.Command) error {
	t := lang.Text
	u := output.New(out, nil, lang).Result()
	terminal := u.Sized && !u.Dumb
	u.Heading(t("KubeNav manages standalone Kubernetes contexts."))
	u.Line("")
	examples := func() {
		u.Heading(t("Common examples"))
		u.HelpLine(presentation.Indent, root.Name(), t("Search and switch the global default"))
		if terminal {
			u.HelpLine(presentation.Indent, root.Name()+" tui", t("Open the terminal library manager"))
			u.HelpLine(presentation.Indent, root.Name()+" ns", t("Switch the effective namespace"))
		}
		u.HelpLine(presentation.Indent, root.Name()+" shell dev", t("Start an isolated shell"))
		u.HelpLine(presentation.Indent, root.Name()+" current", t("Show what is active now"))
		u.HelpLine(presentation.Indent, root.Name()+" COMMAND --help", t("Show command options"))
	}
	if !terminal {
		examples()
		u.Line("")
	}
	for _, group := range []struct {
		title string
		names string
	}{
		{"Switch and inspect", "use shell run path current ns ls show"},
		{"Manage and verify entries", "import repair edit rm probe"},
		{"Library and terminal", "backup restore tui"},
	} {
		u.Heading(t(group.title))
		for _, name := range strings.Fields(group.names) {
			for _, cmd := range root.Commands() {
				if cmd.Name() == name && !cmd.Hidden {
					u.HelpLine(presentation.Indent, root.Name()+" "+cmd.Name(), t(cmd.Short))
					break
				}
			}
		}
		if group.title == "Library and terminal" {
			u.HelpLine(presentation.Indent, root.Name()+" --help", t("Show this help"))
		}
		u.Line("")
	}
	u.Heading(t("Settings"))
	u.Write(presentation.Indent, presentation.Indent, t(`Set "language" (zh-CN, en or auto) in ~/.config/kswitch/config.json (or $XDG_CONFIG_HOME/kswitch/config.json).`), presentation.Plain, true)
	// 终端输出结束时，用户无需回滚就能找到常用入口。
	if terminal {
		u.Line("")
		examples()
	}
	return helpResult(u)
}

func flagNames(f *pflag.Flag) []string {
	names := []string{"--" + f.Name}
	if f.Shorthand != "" {
		names = append([]string{"-" + f.Shorthand}, names...)
	}
	return names
}
