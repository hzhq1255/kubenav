package interaction

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func ParseTags(value string) []string {
	var tags []string
	for _, tag := range strings.Split(value, ",") {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

type Suggestions struct{ Groups, Tags []string }

func (s *Suggestions) Add(metadata model.Metadata) {
	if metadata.Group != "" && !slices.Contains(s.Groups, metadata.Group) {
		s.Groups = append(s.Groups, metadata.Group)
	}
	for _, tag := range metadata.Tags {
		if !slices.Contains(s.Tags, tag) {
			s.Tags = append(s.Tags, tag)
		}
	}
}

func MetadataChanges(lang locale.Language, blank string, before, after model.Metadata) []DetailField {
	old := []string{before.Name, before.Group, strings.Join(before.Tags, ", "), before.Description}
	next := []string{after.Name, after.Group, strings.Join(after.Tags, ", "), after.Description}
	var fields []DetailField
	for i, key := range []string{"Name", "Group", "Tags", "Description"} {
		if old[i] == next[i] {
			continue
		}
		for _, value := range []*string{&old[i], &next[i]} {
			if *value == "" {
				*value = blank
			}
		}
		fields = append(fields, Field(fmt.Sprintf(lang.Text("%s (before)"), lang.Text(key)), old[i]),
			Field(fmt.Sprintf(lang.Text("%s (after)"), lang.Text(key)), next[i]))
	}
	return fields
}
