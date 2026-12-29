package settings_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/settings"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const defaultSettings = "{\n  \"language\": \"zh-CN\"\n}\n"

func TestConcurrentSettingsInitialization(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".config", "kswitch")
	const workers = 12
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			lang, err := settings.LoadLanguage(root)
			if err != nil || lang != locale.SimplifiedChinese {
				t.Errorf("loadLanguage = %v, %v", lang, err)
			}
		})
	}
	wg.Wait()
	path := filepath.Join(root, storage.SettingsFilename)
	got, err := os.ReadFile(path)
	if err != nil || string(got) != defaultSettings {
		t.Fatalf("unexpected default settings: %q, %v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("unexpected settings mode: %v, %v", info, err)
	}
	items, err := os.ReadDir(root)
	if err != nil || len(items) != 1 {
		t.Fatalf("initialization left extra files: %v, %v", items, err)
	}
}

func TestSettingsDoNotFollowSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "original")
	clitest.Put(t, target, `{"language":"en"}`)
	if err := os.Symlink(target, filepath.Join(root, storage.SettingsFilename)); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.LoadLanguage(root); err == nil {
		t.Fatal("settings loader followed a symbolic link")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != `{"language":"en"}` {
		t.Fatalf("configured symlink target was modified: %q, %v", data, err)
	}
}
