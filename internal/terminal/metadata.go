package terminal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func parseTags(value string) []string {
	var tags []string
	for _, tag := range strings.Split(value, ",") {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

type suggestions struct{ groups, tags []string }

func (s *suggestions) add(metadata model.Metadata) {
	if metadata.Group != "" && !slices.Contains(s.groups, metadata.Group) {
		s.groups = append(s.groups, metadata.Group)
	}
	for _, tag := range metadata.Tags {
		if !slices.Contains(s.tags, tag) {
			s.tags = append(s.tags, tag)
		}
	}
}

func (a app) form(context string, metadata *model.Metadata, values suggestions) error {
	u := newCLIUI(a.console.out, a.lang)
	u.heading(a.lang.Text("Management info"))
	u.fields(presentation.Indent, field("Context", context))
	u.note(a.lang.Text("A name is required."), presentation.Plain)
	u.note(a.lang.Text("Enter keeps the value, - clears optional fields, /cancel cancels. Use ?text to find groups or tags."), presentation.Plain)
	var err error
	if metadata.Name, err = a.field("Name", metadata.Name, nil); err != nil {
		return err
	}
	if err = metadata.Validate(); err != nil {
		return err
	}
	if metadata.Group, err = a.field("Group", metadata.Group, append([]string{}, values.groups...)); err != nil {
		return err
	}
	value, err := a.field("Tags (comma-separated)", strings.Join(metadata.Tags, ","), append([]string{}, values.tags...))
	if err != nil {
		return err
	}
	metadata.Tags = parseTags(value)
	metadata.Description, err = a.field("Description", metadata.Description, nil)
	return err
}

func metadataChanges(lang locale.Language, blank string, before, after model.Metadata) []detailField {
	old := []string{before.Name, before.Group, strings.Join(before.Tags, ", "), before.Description}
	next := []string{after.Name, after.Group, strings.Join(after.Tags, ", "), after.Description}
	var fields []detailField
	for i, key := range []string{"Name", "Group", "Tags", "Description"} {
		if old[i] == next[i] {
			continue
		}
		for _, value := range []*string{&old[i], &next[i]} {
			if *value == "" {
				*value = blank
			}
		}
		fields = append(fields, field(fmt.Sprintf(lang.Text("%s (before)"), lang.Text(key)), old[i]),
			field(fmt.Sprintf(lang.Text("%s (after)"), lang.Text(key)), next[i]))
	}
	return fields
}

func (a app) field(label, old string, choices []string) (string, error) {
	u := newCLIUI(a.console.out, a.lang)
	for {
		value, err := a.console.ask(fmt.Sprintf(a.lang.Text("%s [%s]: "), a.lang.Text(label), u.value(old)))
		if err != nil {
			return "", err
		}
		switch value {
		case "/cancel":
			return "", errCancelled
		case "":
			return old, nil
		case "-":
			return "", nil
		}
		if choices != nil && strings.HasPrefix(value, "?") {
			for _, option := range choices {
				if strings.Contains(strings.ToLower(option), strings.ToLower(value[1:])) {
					fmt.Fprintln(a.console.out, presentation.Display(option))
				}
			}
			continue
		}
		return value, nil
	}
}
