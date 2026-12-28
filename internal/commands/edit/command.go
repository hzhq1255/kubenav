package edit

import (
	"io"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

type Options struct {
	Directory interface {
		Entries() ([]model.Entry, error)
		Edit(model.Entry, model.Metadata) error
	}
	Lang        locale.Language
	Choose      func(query, title string) (environment.Item, error)
	Form        func(string, *model.Metadata, interaction.Suggestions) error
	Out, ErrOut io.Writer
	Confirm     func(string) error
}

func New(o Options) *cobra.Command {
	return cli.ExactCommand("edit [NAME|ID]", "Edit management info", func(args []string) error {
		if len(args) > 1 {
			return cli.ErrSyntax
		}
		item, err := o.Choose(strings.Join(args, ""), "Choose a context to edit")
		if err != nil {
			return err
		}
		return o.edit(item.Entry)
	})
}

func (o Options) edit(original model.Entry) error {
	entries, err := o.Directory.Entries()
	if err != nil {
		return err
	}
	var values interaction.Suggestions
	for _, entry := range entries {
		values.Add(entry.Metadata())
	}
	edited := original.Metadata()
	if err := o.Form(original.Context, &edited, values); err != nil {
		return err
	}
	updated := original
	updated.SetMetadata(edited)
	changed := !original.SameMetadata(updated)
	if err := o.preview(original, edited, changed); err != nil {
		return err
	}
	if err := o.Confirm(o.Lang.Text("Save this entry's management info?")); err != nil {
		return err
	}
	if err := o.Directory.Edit(original, edited); err != nil {
		return err
	}
	o.saved(edited.Name, changed)
	return nil
}

func (o Options) preview(original model.Entry, edited model.Metadata, changed bool) error {
	u, output := view.NewPreview(o.ErrOut, o.Lang)
	u.Heading(o.Lang.Text("Edit preview"))
	u.Fields(presentation.Indent, interaction.Field("Name", original.Name), interaction.Field("ID", original.ID))
	if changed {
		u.Fields(presentation.Indent, interaction.MetadataChanges(o.Lang, u.Blank(), original.Metadata(), edited)...)
	} else {
		u.Fields(presentation.Indent, interaction.Field("Changes", o.Lang.Text("None")))
	}
	return output.Check()
}

func (o Options) saved(name string, changed bool) {
	result := view.New(o.Out, o.Lang)
	if changed {
		result.Result("Management info saved", name, presentation.Success)
	} else {
		result.Note(o.Lang.Text("No changes to management info."), presentation.Plain)
	}
}
