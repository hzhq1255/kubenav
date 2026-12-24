package directory

import (
	"errors"
	"slices"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/managed"
)

var ErrMetadataChanged = errors.New("management info changed after selection; re-run edit")
var ErrTagConflict = errors.New("cannot add and remove the same tag")

type BatchEdit struct {
	Group               *string // nil 保留原分组，空串清空分组。
	AddTags, RemoveTags []string
}

type MetadataChange struct {
	Original catalog.Entry
	Updated  catalog.Metadata
}

// PreviewBatch 保留选择顺序和未变化项，提交时也要复核这些条目。
func PreviewBatch(originals []catalog.Entry, edit BatchEdit) ([]MetadataChange, error) {
	for _, tag := range edit.AddTags {
		if slices.Contains(edit.RemoveTags, tag) {
			return nil, ErrTagConflict
		}
	}
	changes := make([]MetadataChange, 0, len(originals))
	for _, original := range originals {
		original.Tags = slices.Clone(original.Tags)
		updated := original.Metadata()
		if edit.Group != nil {
			updated.Group = *edit.Group
		}
		updated.Tags = slices.DeleteFunc(updated.Tags, func(tag string) bool {
			return slices.Contains(edit.RemoveTags, tag)
		})
		for _, tag := range edit.AddTags {
			if !slices.Contains(updated.Tags, tag) {
				updated.Tags = append(updated.Tags, tag)
			}
		}
		changes = append(changes, MetadataChange{Original: original, Updated: updated})
	}
	if err := validateBatch(changes); err != nil {
		return nil, err
	}
	return changes, nil
}

func validateBatch(changes []MetadataChange) error {
	if len(changes) == 0 {
		return errors.New("no entries selected for batch edit")
	}
	seen := make(map[string]bool, len(changes))
	for _, change := range changes {
		original, updated := change.Original, change.Updated
		if seen[original.ID] {
			return errors.New("duplicate entry ID in batch edit")
		}
		seen[original.ID] = true
		if original.Name != updated.Name || original.Description != updated.Description {
			return errors.New("batch edit can only change groups and tags")
		}
		if err := updated.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (w directory) Edit(original catalog.Entry, updated catalog.Metadata) error {
	if err := updated.Validate(); err != nil {
		return err
	}
	return w.applyMetadata([]MetadataChange{{Original: original, Updated: updated}}, false)
}

func (w directory) EditBatch(changes []MetadataChange) error {
	if err := validateBatch(changes); err != nil {
		return err
	}
	return w.applyMetadata(changes, true)
}

func (w directory) applyMetadata(changes []MetadataChange, skipUnchanged bool) error {
	return w.store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		byID := make(map[string]*catalog.Entry, len(entries))
		for i := range entries {
			byID[entries[i].ID] = &entries[i]
		}
		pending := make([]library.Change, 0, len(changes))
		for _, change := range changes {
			current := byID[change.Original.ID]
			if current == nil {
				return managed.ErrEntryMissing
			}
			if !current.SameMetadata(change.Original) {
				return ErrMetadataChanged
			}
			// 只更新锁内最新记录的管理信息，保留预览后的刷新和探测结果。
			entry := *current
			entry.SetMetadata(change.Updated)
			if skipUnchanged && current.SameMetadata(entry) {
				continue
			}
			pending = append(pending, library.Change{Entry: entry})
		}
		if len(pending) == 0 {
			return nil
		}
		return tx.Apply(pending)
	})
}
