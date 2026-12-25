package terminal

import (
	"fmt"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
	"github.com/spf13/cobra"
)

func (a app) remove(query string) error {
	item, err := a.choose(query)
	if err != nil {
		return err
	}
	plan, err := a.environment.PlanRemoval(item.ID, os.Getenv("KUBECONFIG"))
	tr := a.lang.Text
	if plan != nil {
		u, output := newPreviewUI(a.console.out, a.lang)
		writeCLIRemovalPreview(u, plan.Preview(), err == nil)
		if displayErr := output.check(); displayErr != nil {
			return displayErr
		}
	}
	if err != nil {
		return err
	}
	if err := a.console.confirm(tr("Delete this entry and its credential file?")); err != nil {
		return err
	}
	if err := plan.Commit(); err != nil {
		return err
	}
	newCLIUI(a.out, a.lang).result("Deleted entry and credential file", plan.Preview().Entry.Name, uiSuccess)
	return nil
}

func writeCLIRemovalPreview(u cliUI, preview activation.RemovalPreview, includeReferences bool) {
	tr := u.lang.Text
	u.heading(tr("Delete entry"))
	u.fields(uiIndent, field("Name", preview.Entry.Name), field("ID", preview.Entry.ID),
		field("Config file", preview.Path), field("API Server", preview.Server))
	if !includeReferences {
		return
	}
	u.note(tr("Global default: not referenced"), uiPlain)
	if preview.Copies > 0 {
		u.note(tr("Active sessions will keep using their copies after deletion."), uiWarning)
	}
	for _, ref := range preview.References {
		label := "Referenced by this session's KUBECONFIG"
		if ref.Err != nil {
			label = "Could not check KUBECONFIG path"
		}
		u.fields(uiIndent, detailField{label, ref.Path, uiWarning})
	}
	u.note(tr("Other shells may still reference this config; they cannot be checked here."), uiWarning)
}

func writeRemovalPreview(out io.Writer, lang locale.Language, preview activation.RemovalPreview, includeReferences bool) {
	tr := lang.Text
	fmt.Fprintf(out, tr("Delete %s (%s) | API Server: %s\nConfig: %s\n"),
		display(preview.Entry.Name), preview.Entry.ID, display(preview.Server), display(preview.Path))
	if !includeReferences {
		return
	}
	fmt.Fprintln(out, tr("Global default: not referenced"))
	if preview.Copies > 0 {
		fmt.Fprintln(out, tr("Active sessions will keep using their copies after deletion."))
	}
	for _, ref := range preview.References {
		if ref.Err != nil {
			fmt.Fprintf(out, tr("Could not check KUBECONFIG path: %s\n"), display(ref.Path))
		} else {
			fmt.Fprintf(out, tr("Current shell's KUBECONFIG references this entry via %s\n"), display(ref.Path))
		}
	}
	fmt.Fprintln(out, tr("Other shells may still reference this config; they cannot be checked here."))
}

func (a app) newRemoveCommand() *cobra.Command {
	return exactCommand("rm [NAME|ID]", "Preview references, then confirm deletion", func(args []string) error {
		if len(args) == 0 {
			return a.remove("")
		}
		if len(args) > 1 {
			return flagSyntax
		}
		return a.remove(args[0])
	})
}
