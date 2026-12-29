package storage

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func writeV1Snapshot(path string, entries []model.Entry) error {
	return writeSnapshot(path, entries, activeLayout(1))
}

func storeFor(t testing.TB, path string) Store {
	t.Helper()
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func changeFor(t testing.TB, contents string) Change {
	t.Helper()
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	return Change{Entry: model.Entry{ID: id, Digest: Digest([]byte(contents)), Name: "name", Context: "context"}, Data: []byte(contents)}
}

func fixedChange(digit, contents string) Change {
	return Change{Entry: model.Entry{ID: strings.Repeat(digit, 32), Digest: Digest([]byte(contents)), Name: "name", Context: "context"}, Data: []byte(contents)}
}

func replacement(c Change, contents string) Change {
	c.Data = []byte(contents)
	c.Entry.Digest = Digest(c.Data)
	return c
}

func mustApply(t testing.TB, s Store, changes ...Change) {
	t.Helper()
	if err := s.withSession(func(tx *session) error { return tx.Apply(changes) }); err != nil {
		t.Fatal(err)
	}
}

func assertSession(t *testing.T, tx *session, changes ...Change) {
	t.Helper()
	entries, err := tx.List()
	if err != nil || len(entries) != len(changes) {
		t.Fatalf("list entries: %+v, %v", entries, err)
	}
	listed := make(map[string]model.Entry, len(entries))
	for _, entry := range entries {
		listed[entry.ID] = entry
	}
	for _, c := range changes {
		if !reflect.DeepEqual(listed[c.Entry.ID], c.Entry) {
			t.Fatalf("unexpected entry %+v, want %+v", listed[c.Entry.ID], c.Entry)
		}
		data, err := tx.Read(c.Entry)
		if err != nil || !bytes.Equal(data, c.Data) {
			t.Fatalf("unexpected config %q, want %q (%v)", data, c.Data, err)
		}
	}
}

func assertMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != mode {
		t.Fatalf("%s has mode %s, want %s", path, info.Mode(), mode)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s absent, got %v", path, err)
	}
}

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func requireFailure(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("want failure containing %q, got %v", reason, err)
	}
}
