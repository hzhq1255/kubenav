package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestLanguageRejectsInvalidRoot(t *testing.T) {
	for _, root := range []string{"", "/"} {
		lang, err := LoadLanguage(root)
		if err == nil || lang != locale.English {
			t.Fatalf("root=%q lang=%v err=%v", root, lang, err)
		}
	}
}

func TestInitializationRechecksExistingPreferencesUnderLock(t *testing.T) {
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "config.json")
	// 模拟首次读取时文件缺失，获取锁前另一个进程已发布自定义偏好。
	const existing = `{"language":"en","custom":true}`
	if err := os.WriteFile(path, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := initializeSettings(store, path)
	if err != nil || string(data) != existing {
		t.Fatalf("未返回已有偏好：%q %v", data, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != existing {
		t.Fatalf("已有偏好被改写：%q %v", got, err)
	}
}

func TestLanguageSizeBoundary(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	const prefs = `{"language":"en","custom":true}`
	for _, size := range []int{65536, 65537} {
		data := prefs + strings.Repeat(" ", size-len(prefs))
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		lang, err := LoadLanguage(root)
		if size == 65536 {
			if err != nil || lang != locale.English {
				t.Fatalf("64 KiB: %v %v", lang, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "settings exceed 64 KiB") {
			t.Fatalf("超限配置：%v", err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != data {
			t.Fatalf("配置被改写：%v", err)
		}
	}
}

func TestLanguageRejectsLinkedRootAndDirectoryFile(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "kswitch")
	target := t.TempDir()
	if err := os.Symlink(target, root); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLanguage(root); err == nil || !strings.Contains(err.Error(), "settings directory must not be a symlink") {
		t.Fatalf("配置目录软链：%v", err)
	}
	if files, err := os.ReadDir(target); err != nil || len(files) != 0 {
		t.Fatalf("软链目标发生变化：%v %v", files, err)
	}
	if err := os.Mkdir(filepath.Join(target, "config.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLanguage(target); err == nil || !strings.Contains(err.Error(), "settings must be a regular file") {
		t.Fatalf("配置文件为目录：%v", err)
	}
}
