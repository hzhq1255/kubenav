package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdoptUpdatesDigestWithoutRewritingFile(t *testing.T) {
	store := storeFor(t, filepath.Join(t.TempDir(), "library"))
	original := fixedChange("a", "apiVersion: v1\n")
	if err := store.withSession(func(tx *session) error {
		return tx.Apply([]Change{original})
	}); err != nil {
		t.Fatal(err)
	}

	edited := []byte("apiVersion: v1\nkind: Config\n")
	if err := os.WriteFile(store.Path(original.Entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}
	adopted := original.Entry
	adopted.Digest = Digest(edited)
	if err := store.withSession(func(tx *session) error {
		return tx.Apply([]Change{{Entry: adopted, Adopt: true}})
	}); err != nil {
		t.Fatal(err)
	}

	if err := store.withSession(func(tx *session) error {
		data, err := tx.Read(adopted)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, edited) {
			return os.ErrInvalid
		}
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].Digest != adopted.Digest {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	wrong := adopted
	wrong.Digest = Digest([]byte("other"))
	err := store.withSession(func(tx *session) error {
		return tx.Apply([]Change{{Entry: wrong, Adopt: true}})
	})
	if err == nil || !strings.Contains(err.Error(), "adopted digest does not match current file") {
		t.Fatalf("err = %v; want adopted digest mismatch", err)
	}

	err = store.withSession(func(tx *session) error {
		return tx.Apply([]Change{{Entry: adopted, Data: edited, Adopt: true}})
	})
	if err == nil || !strings.Contains(err.Error(), "adopt change cannot contain config data") {
		t.Fatalf("err = %v; want adopt/data rejection", err)
	}
}
