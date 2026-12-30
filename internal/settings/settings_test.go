package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

type settingsLock func(func() error) error

func (lock settingsLock) WithLock(fn func() error) error { return lock(fn) }

func TestInitializationReadsPreferencesOnlyWhileLocked(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	const existing = `{"language":"en","custom":true}`
	lock := settingsLock(func(fn func() error) error {
		// 进入锁时偏好刚刚出现，退出时立即移走，锁外读取拿不到它。
		if err := os.WriteFile(path, []byte(existing), 0600); err != nil {
			t.Fatal(err)
		}
		// 用固定的旧时间识别临时文件创建后又被删除的情况。
		stamp := time.Unix(1000000000, 0)
		if err := os.Chtimes(root, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		err := fn()
		info, statErr := os.Stat(root)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if !info.ModTime().Equal(stamp) {
			t.Error("锁内已有偏好，仍修改了配置目录")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return err
	})
	data, err := initializeSettings(lock, path)
	if err != nil || string(data) != existing {
		t.Fatalf("未读取锁内出现的偏好：%q %v", data, err)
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
		} else if err == nil || !strings.Contains(err.Error(), "配置超过 64 KiB / settings exceed 64 KiB") {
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
	if _, err := LoadLanguage(root); err == nil || !strings.Contains(err.Error(), "配置目录必须是普通目录 / settings directory must not be a symlink") {
		t.Fatalf("配置目录软链：%v", err)
	}
	if files, err := os.ReadDir(target); err != nil || len(files) != 0 {
		t.Fatalf("软链目标发生变化：%v %v", files, err)
	}
	if err := os.Mkdir(filepath.Join(target, "config.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLanguage(target); err == nil || !strings.Contains(err.Error(), "配置必须是普通文件 / settings must be a regular file") {
		t.Fatalf("配置文件为目录：%v", err)
	}
}
