package edit

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/spf13/cobra"
)

type Options struct {
	Directory interface {
		Entries() ([]model.Entry, error)
		Edit(model.Entry, model.Metadata) error
	}
	Lang    locale.Language
	Choose  func(query, title string) (environment.Item, error)
	Form    func(string, *model.Metadata, interaction.Suggestions) error
	Preview func(original model.Entry, edited model.Metadata, changed bool) error
	Confirm func(string) error
	Saved   func(name string, changed bool)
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
	if err := o.Preview(original, edited, changed); err != nil {
		return err
	}
	if err := o.Confirm(o.Lang.Text("Save this entry's management info?")); err != nil {
		return err
	}
	if err := o.Directory.Edit(original, edited); err != nil {
		return err
	}
	o.Saved(edited.Name, changed)
	return nil
}
