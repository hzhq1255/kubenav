package directory

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/managed"
)

func TestPreviewBatch(t *testing.T) {
	a := catalog.Entry{ID: "b", Name: "same", Group: "old", Description: "keep", Tags: []string{"z", "drop", "a"}}
	b := catalog.Entry{ID: "a", Name: "same", Tags: []string{"x", "y"}}
	changes, err := PreviewBatch([]catalog.Entry{a, b}, BatchEdit{
		AddTags: []string{"x", "y", "x"}, RemoveTags: []string{"drop", "missing"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := a.Metadata()
	want.Tags = []string{"z", "a", "x", "y"}
	if !reflect.DeepEqual(changes, []MetadataChange{{a, want}, {b, b.Metadata()}}) {
		t.Fatalf("preview = %+v", changes)
	}
	changes[0].Updated.Tags[0] = "changed"
	a.Tags[1] = "changed"
	if !slices.Equal(changes[0].Original.Tags, []string{"z", "drop", "a"}) || a.Tags[0] != "z" {
		t.Fatal("预览与输入共享了可变标签")
	}
	clear := ""
	changes, err = PreviewBatch([]catalog.Entry{a}, BatchEdit{Group: &clear})
	if err != nil || changes[0].Updated.Group != "" || !slices.Equal(changes[0].Updated.Tags, a.Tags) {
		t.Fatalf("clear group: %+v, %v", changes, err)
	}
}

func TestBatchRejectsInvalidChanges(t *testing.T) {
	a := catalog.Entry{ID: "a", Name: "alpha"}
	bad := catalog.Entry{ID: "b", Name: " "}
	for _, entries := range [][]catalog.Entry{nil, {a, a}, {a, bad}} {
		if changes, err := PreviewBatch(entries, BatchEdit{}); err == nil || changes != nil {
			t.Fatalf("accepted preview: %+v", changes)
		}
		var changes []MetadataChange
		for _, entry := range entries {
			changes = append(changes, MetadataChange{entry, entry.Metadata()})
		}
		if New(nil).EditBatch(changes) == nil {
			t.Fatalf("accepted batch: %+v", changes)
		}
	}
	if _, err := PreviewBatch([]catalog.Entry{a}, BatchEdit{AddTags: []string{"x"}, RemoveTags: []string{"x"}}); !errors.Is(err, ErrTagConflict) {
		t.Fatalf("未识别冲突标签：%v", err)
	}
	for _, m := range []catalog.Metadata{{Name: "new"}, {Name: a.Name, Description: "new"}} {
		if New(nil).EditBatch([]MetadataChange{{a, m}}) == nil {
			t.Fatalf("accepted metadata: %+v", m)
		}
	}
	if New(nil).Edit(a, bad.Metadata()) == nil {
		t.Fatal("接受了空白名称")
	}
}

type countedStore struct {
	library.Store
	transactions, applies, writes int
}

type countedTransaction struct {
	library.Transaction
	store *countedStore
}

func (s *countedStore) InTransaction(run func(library.Transaction) error) error {
	s.transactions++
	return s.Store.InTransaction(func(tx library.Transaction) error {
		return run(countedTransaction{tx, s})
	})
}

func (tx countedTransaction) Apply(changes []library.Change) error {
	tx.store.applies++
	tx.store.writes += len(changes)
	return tx.Transaction.Apply(changes)
}

func TestEditBatchTransaction(t *testing.T) {
	t.Run("unchanged", func(t *testing.T) {
		store, a := catalogFixture(t, catalog.Probe{})
		counts := &countedStore{Store: store}
		d := New(counts)
		if err := d.EditBatch([]MetadataChange{{a, a.Metadata()}}); err != nil || counts.applies != 0 || counts.transactions != 1 {
			t.Fatalf("批量无变化只复核：applies=%d err=%v", counts.applies, err)
		}
		if err := d.Edit(a, a.Metadata()); err != nil || counts.applies != 1 {
			t.Fatalf("单项仍提交：applies=%d err=%v", counts.applies, err)
		}
	})
	for _, scenario := range []string{"refresh", "partial", "rename", "delete"} {
		t.Run(scenario, func(t *testing.T) {
			store, a := catalogFixture(t, catalog.Probe{})
			b := a
			b.ID, b.Group, b.Tags = strings.Repeat("e", 32), "team", []string{"new"}
			if scenario == "refresh" {
				b.Group, b.Tags = "old", []string{"keep"}
			}
			if err := store.InTransaction(func(tx library.Transaction) error {
				return tx.Apply([]library.Change{{Entry: b, Data: []byte(catalogConfig)}})
			}); err != nil {
				t.Fatal(err)
			}
			// 冲突场景的末项已经符合目标，仍须参与并发复核。
			group := "team"
			changes, err := PreviewBatch([]catalog.Entry{a, b}, BatchEdit{Group: &group, AddTags: []string{"new"}})
			if err != nil {
				t.Fatal(err)
			}
			data := catalogConfig
			switch scenario {
			case "refresh":
				data = strings.Replace(catalogConfig, "default", "next", 1)
				a.Digest = library.Digest([]byte(data))
				a.Probe = catalog.Probe{Time: time.Unix(1000, 0).UTC(), Status: "available", Version: "v1", Outcome: catalog.ProbePassed}
				if err := store.InTransaction(func(tx library.Transaction) error {
					return tx.Apply([]library.Change{{Entry: a, Data: []byte(data)}})
				}); err != nil {
					t.Fatal(err)
				}
			case "rename":
				m := b.Metadata()
				m.Name = "renamed"
				if err := New(store).Edit(b, m); err != nil {
					t.Fatal(err)
				}
				b.SetMetadata(m)
			case "delete":
				if err := store.InTransaction(func(tx library.Transaction) error {
					return tx.Apply([]library.Change{{Entry: b, Delete: true}})
				}); err != nil {
					t.Fatal(err)
				}
			}
			counts := &countedStore{Store: store}
			err = New(counts).EditBatch(changes)
			if counts.transactions != 1 {
				t.Fatalf("transactions = %d", counts.transactions)
			}
			if scenario == "refresh" || scenario == "partial" {
				writes := 1
				a.Group, a.Tags = "team", []string{"new"}
				if scenario == "refresh" {
					writes++
					b.Group, b.Tags = "team", []string{"keep", "new"}
				}
				if err != nil || counts.applies != 1 || counts.writes != writes {
					t.Fatalf("applies = %d, writes = %d, want %d, err = %v", counts.applies, counts.writes, writes, err)
				}
			} else {
				wantErr := ErrMetadataChanged
				if scenario == "delete" {
					wantErr = managed.ErrEntryMissing
				}
				if counts.applies != 0 || !errors.Is(err, wantErr) {
					t.Fatalf("conflict: applies = %d, err = %v, want %v", counts.applies, err, wantErr)
				}
			}
			want := map[string]catalog.Entry{a.ID: a, b.ID: b}
			if scenario == "delete" {
				delete(want, b.ID)
				if _, err := os.Stat(store.Path(b.ID)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("deleted YAML: %v", err)
				}
			}
			got, err := New(store).Entries()
			if err != nil || len(got) != len(want) {
				t.Fatalf("entries = %+v, err = %v", got, err)
			}
			for _, entry := range got {
				if !reflect.DeepEqual(entry, want[entry.ID]) {
					t.Fatalf("entry = %+v, want %+v", entry, want[entry.ID])
				}
				yaml, err := os.ReadFile(store.Path(entry.ID))
				if err != nil || (entry.ID == a.ID && string(yaml) != data) || (entry.ID == b.ID && string(yaml) != catalogConfig) {
					t.Fatalf("YAML changed for %s: %v", entry.ID, err)
				}
			}
		})
	}
}
