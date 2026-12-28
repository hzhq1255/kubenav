package terminal

import (
	"fmt"
	"io"
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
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
		if err := output.check(); err != nil {
			return err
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
	newCLIUI(a.out, a.lang).result("Deleted entry and credential file", plan.Preview().Entry.Name, presentation.Success)
	return nil
}

func writeCLIRemovalPreview(u cliUI, preview activation.RemovalPreview, includeReferences bool) {
	tr := u.lang.Text
	u.heading(tr("Delete entry"))
	u.fields(presentation.Indent, interaction.Field("Name", preview.Entry.Name), interaction.Field("ID", preview.Entry.ID),
		interaction.Field("Config file", preview.Path), interaction.Field("API Server", preview.Server))
	if !includeReferences {
		return
	}
	u.note(tr("Global default: not referenced"), presentation.Plain)
	if preview.Copies > 0 {
		u.note(tr("Active sessions will keep using their copies after deletion."), presentation.Warning)
	}
	for _, ref := range preview.References {
		label := "Referenced by this session's KUBECONFIG"
		if ref.Err != nil {
			label = "Could not check KUBECONFIG path"
		}
		u.fields(presentation.Indent, interaction.DetailField{Label: label, Value: ref.Path, Role: presentation.Warning})
	}
	u.note(tr("Other shells may still reference this config; they cannot be checked here."), presentation.Warning)
}

func writeRemovalPreview(out io.Writer, lang locale.Language, preview activation.RemovalPreview, includeReferences bool) {
	tr := lang.Text
	fmt.Fprintf(out, tr("Delete %s (%s) | API Server: %s\nConfig: %s\n"),
		presentation.Display(preview.Entry.Name), preview.Entry.ID, presentation.Display(preview.Server), presentation.Display(preview.Path))
	if !includeReferences {
		return
	}
	fmt.Fprintln(out, tr("Global default: not referenced"))
	if preview.Copies > 0 {
		fmt.Fprintln(out, tr("Active sessions will keep using their copies after deletion."))
	}
	for _, ref := range preview.References {
		if ref.Err != nil {
			fmt.Fprintf(out, tr("Could not check KUBECONFIG path: %s\n"), presentation.Display(ref.Path))
		} else {
			fmt.Fprintf(out, tr("Current shell's KUBECONFIG references this entry via %s\n"), presentation.Display(ref.Path))
		}
	}
	fmt.Fprintln(out, tr("Other shells may still reference this config; they cannot be checked here."))
}

func (a app) newRemoveCommand() *cobra.Command {
	return cli.ExactCommand("rm [NAME|ID]", "Preview references, then confirm deletion", func(args []string) error {
		if len(args) == 0 {
			return a.remove("")
		}
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		return a.remove(args[0])
	})
}
