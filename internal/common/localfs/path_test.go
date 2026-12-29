package localfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDirTraversesLinkBeforeParent(t *testing.T) {
	home := t.TempDir()
	child := filepath.Join(home, "real", "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	path, err := Absolute(home, "~/link/..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ResolveDir(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Dir(child))
	if err != nil || got != want {
		t.Fatalf("应解析到软链目标的父目录：got %q want %q err %v", got, want, err)
	}
	if err := os.Remove(child); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveDir(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("断链后不应回退到词法父目录：%v", err)
	}
}
