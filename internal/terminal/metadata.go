package terminal

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (a app) form(context string, metadata *model.Metadata, values interaction.Suggestions) error {
	u := view.New(a.console.Out, a.lang)
	u.Heading(a.lang.Text("Management info"))
	u.Fields(presentation.Indent, interaction.Field("Context", context))
	u.Note(a.lang.Text("A name is required."), presentation.Plain)
	u.Note(a.lang.Text("Enter keeps the value, - clears optional fields, /cancel cancels. Use ?text to find groups or tags."), presentation.Plain)
	var err error
	if metadata.Name, err = a.field("Name", metadata.Name, nil); err != nil {
		return err
	}
	if err = metadata.Validate(); err != nil {
		return err
	}
	if metadata.Group, err = a.field("Group", metadata.Group, append([]string{}, values.Groups...)); err != nil {
		return err
	}
	value, err := a.field("Tags (comma-separated)", strings.Join(metadata.Tags, ","), append([]string{}, values.Tags...))
	if err != nil {
		return err
	}
	metadata.Tags = interaction.ParseTags(value)
	metadata.Description, err = a.field("Description", metadata.Description, nil)
	return err
}

func (a app) field(label, old string, choices []string) (string, error) {
	u := view.New(a.console.Out, a.lang)
	for {
		value, err := a.console.Ask(fmt.Sprintf(a.lang.Text("%s [%s]: "), a.lang.Text(label), u.Value(old)))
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
					fmt.Fprintln(a.console.Out, presentation.Display(option))
				}
			}
			continue
		}
		return value, nil
	}
}
