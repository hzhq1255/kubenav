package importcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type names []string

func (n *names) String() string { return strings.Join(*n, ", ") }

func (n *names) Set(value string) error {
	*n = append(*n, value)
	return nil
}

type importRequest struct {
	source      importing.ImportSource
	metadata    model.Metadata
	contexts    names
	all, noEdit bool
	refresh     bool
}

type Options struct {
	Planner interface {
		PlanImport(importing.ImportDraft, bool) (importing.ImportPlan, []model.Metadata, error)
	}
	Lang    locale.Language
	Source  func() (importing.ImportSource, error)
	Collect func(importing.ImportSource, model.Metadata, []string, bool) (importing.ImportDraft, []importing.ImportProblem, error)
	Form    func(string, *model.Metadata, interaction.Suggestions) error
	ErrOut  io.Writer
	Confirm func(string) error
}

func New(o Options) *cobra.Command {
	return cli.FlagCommand("import [FILE]", "Select contexts, edit, preview, confirm", func(fs *flag.FlagSet) func([]string) error {
		var request importRequest
		legacy := fs.Bool("legacy", false, "Read old ~/.kube/config-* files")
		host := fs.String("ssh", "", "OpenSSH handles host trust and authentication; prompts require a TTY")
		fs.StringVar(&request.source.Path, "remote-path", "", "Remote kubeconfig path (requires --ssh)")
		fs.BoolVar(&request.refresh, "refresh", false, "Refresh matching source and context in place")
		fs.BoolVar(&request.all, "all-contexts", false, "Import all contexts")
		fs.BoolVar(&request.noEdit, "no-edit", false, "Use initial metadata without editing; still confirm")
		fs.Var(&request.contexts, "context", "Select a context by name (repeatable)")
		fs.StringVar(&request.metadata.Name, "name", "", "Initial display name")
		fs.StringVar(&request.metadata.Group, "group", "", "Initial group")
		tags := fs.String("tags", "", "Comma-separated initial tags")
		fs.StringVar(&request.metadata.Description, "description", "", "Initial description")
		return func(args []string) error {
			if len(args) > 1 || (*legacy && (*host != "" || len(args) > 0)) ||
				(*host != "" && len(args) > 0) || (request.source.Path != "" && *host == "") ||
				(request.all && len(request.contexts) > 0) {
				return cli.ErrSyntax
			}
			switch {
			case *legacy:
				request.source.Kind = importing.LegacyFiles
			case *host != "":
				request.source.Kind, request.source.Locator = importing.SSHHost, *host
			case len(args) > 0 && args[0] != "":
				request.source.Kind, request.source.Locator = importing.LocalFile, args[0]
			}
			request.metadata.Tags = interaction.ParseTags(*tags)
			return o.runImport(request)
		}
	})
}

func (o Options) runImport(request importRequest) error {
	if request.source.Kind == "" {
		source, err := o.Source()
		if err != nil {
			return err
		}
		request.source = source
	}
	draft, problems, err := o.Collect(request.source, request.metadata, request.contexts, request.all)
	if errors.Is(err, context.Canceled) {
		return interaction.ErrCancelled
	}
	if err != nil {
		return err
	}
	plan, existing, err := o.Planner.PlanImport(draft, request.refresh)
	if err != nil {
		return err
	}
	tr := o.Lang.Text
	if !request.noEdit {
		if err := interaction.EditImport(plan, existing, o.Form); err != nil {
			return err
		}
	}
	items := plan.Items()
	u, output := view.NewPreview(o.ErrOut, o.Lang)
	writePreview(u, request.source, items, problems)
	if err := output.Check(); err != nil {
		return errors.New("cannot display import preview")
	}
	if !plan.HasChanges() {
		if len(problems) > 0 {
			return errors.New("no valid changes to import")
		}
		u.Note(tr("No changes to write."), presentation.Plain)
		return nil
	}
	if err := o.Confirm(tr("Write the previewed changes?")); err != nil {
		return err
	}
	committed, err := plan.Commit()
	if err == nil {
		count := len(committed.IDs)
		if skipped := len(items) + len(problems) - count; skipped > 0 {
			u.Note(fmt.Sprintf(tr("Saved %d entries; %d not written (see preview)."), count, skipped), presentation.Warning)
		} else {
			u.Note(strings.TrimSuffix(fmt.Sprintf(tr("Saved %d entries.\n"), count), "\n"), presentation.Success)
		}
	}
	return err
}

func writePreview(u view.UI, source importing.ImportSource, items []importing.ImportItem, problems []importing.ImportProblem) {
	tr := u.Lang.Text
	title := "Import preview"
	if interaction.OnlyRefreshItems(items) {
		title = "Refresh preview"
		source = importing.ImportSource{}
	}
	u.Heading(tr(title))
	u.Fields(presentation.Indent, interaction.Field("Target", tr("Active library")))
	switch source.Kind {
	case importing.LocalFile:
		u.Fields(presentation.Indent, interaction.Field("Local kubeconfig file", source.Locator))
	case importing.LegacyFiles:
		u.Note(tr("Legacy ~/.kube/config-* files"), presentation.Plain)
	case importing.SSHHost:
		path := source.Path
		if path == "" {
			path = importing.DefaultRemotePath
		}
		u.Fields(presentation.Indent, interaction.Field("SSH host", source.Locator), interaction.Field("Source path", path))
	}
	writeItem := func(item importing.ImportItem) {
		role := presentation.Plain
		if item.Action == importing.ImportAdd || item.Action == importing.ImportRefresh {
			role = presentation.Focus
		}
		u.Result(interaction.ImportActionLabel(item.Action), item.Metadata.Name, role)
		if item.Action == importing.ImportRefresh {
			fields, notes := interaction.RefreshPreview(u.Lang, item)
			u.Fields(presentation.Indent, fields...)
			for _, note := range notes {
				u.Note(note, presentation.Plain)
			}
			return
		}
		reason := tr(interaction.ImportReasonLabel(item.Reason))
		if item.ExistingID != "" {
			reason += " " + item.ExistingID
		}
		fields := []interaction.DetailField{interaction.Field("Context", item.Context), interaction.Field("API Server", item.Server), interaction.Field("Reason", reason)}
		if item.Action == importing.ImportAdd {
			for _, f := range []interaction.DetailField{interaction.Field("Group", item.Metadata.Group), interaction.Field("Tags", strings.Join(item.Metadata.Tags, ", ")),
				interaction.Field("Description", item.Metadata.Description)} {
				if f.Value != "" {
					fields = append(fields, f)
				}
			}
		}
		if len(item.Dependencies) > 0 {
			fields = append(fields, interaction.Field("Dependencies", u.Lang.Dependencies(item.Dependencies)))
		}
		u.Fields(presentation.Indent, fields...)
		if item.Action == importing.ImportAdd && item.ExistingServer {
			u.Note(tr("API Server also used by an existing entry"), presentation.Warning)
		}
	}
	fmt.Fprintln(u.Out)
	for _, item := range items {
		writeItem(item)
	}
	for _, problem := range problems {
		u.Result("Invalid", problem.Source, presentation.Warning)
		var fields []interaction.DetailField
		if problem.Context != "" {
			fields = append(fields, interaction.Field("Context", problem.Context))
		}
		fields = append(fields, interaction.Field("Reason", u.Lang.Localize(problem.Err).Error()))
		u.Fields(presentation.Indent, fields...)
	}
}
