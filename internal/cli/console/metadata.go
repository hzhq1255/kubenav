package console

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (c Console) MetadataForm(context string, metadata *model.Metadata, values interaction.Suggestions) error {
	return c.ImportForm(context, metadata, values, interaction.ImportProgress{})
}

func (c Console) ImportForm(context string, metadata *model.Metadata, values interaction.Suggestions, progress interaction.ImportProgress) error {
	u := c.Message()
	if !u.Sized || u.Dumb {
		progress = interaction.ImportProgress{}
	}
	u.ReportHeading(progress.Title(c.Lang))
	u.Fields(presentation.Indent, interaction.Field("Context", context))
	if progress.Total > 1 {
		u.Note(c.Lang.Text("/cancel discards the entire import."), presentation.Warning)
	}
	u.Note(c.Lang.Text("A name is required."), presentation.Plain)
	u.Note(c.Lang.Text("Enter keeps the value, - clears optional fields, /cancel cancels. Use ?text to find groups or tags."), presentation.Plain)
	if err := u.Err(); err != nil {
		return err
	}
	var err error
	if metadata.Name, err = c.field("Name", metadata.Name, nil); err != nil {
		return err
	}
	if err = metadata.Validate(); err != nil {
		return err
	}
	if metadata.Group, err = c.field("Group", metadata.Group, append([]string{}, values.Groups...)); err != nil {
		return err
	}
	value, err := c.field("Tags (comma-separated)", strings.Join(metadata.Tags, ","), append([]string{}, values.Tags...))
	if err != nil {
		return err
	}
	metadata.Tags = interaction.ParseTags(value)
	metadata.Description, err = c.field("Description", metadata.Description, nil)
	return err
}

func (c Console) field(label, old string, choices []string) (string, error) {
	u := c.Message()
	for {
		value, err := c.Ask(fmt.Sprintf(c.Lang.Text("%s [%s]: "), c.Lang.Text(label), u.Value(old)))
		if err != nil {
			return "", err
		}
		switch value {
		case "/cancel":
			return "", interaction.ErrCancelled
		case "":
			return old, nil
		case "-":
			return "", nil
		}
		if choices != nil && strings.HasPrefix(value, "?") {
			for _, option := range choices {
				if strings.Contains(strings.ToLower(option), strings.ToLower(value[1:])) {
					u.Line(presentation.Display(option))
				}
			}
			if err := u.Err(); err != nil {
				return "", err
			}
			continue
		}
		return value, nil
	}
}
