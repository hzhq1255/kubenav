package settings

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/localfs"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const defaultSettings = "{\n  \"language\": \"zh-CN\"\n}\n"

type preferences struct {
	Language string `json:"language"`
}

// LoadLanguage 从配置目录读取语言偏好，首次使用时在目录锁内发布默认文件。
func LoadLanguage(root string) (locale.Language, error) {
	store, err := storage.New(root)
	if err != nil {
		return locale.English, err
	}
	path := filepath.Join(store.Root, storage.SettingsFilename)
	data, err := readSettings(path)
	if errors.Is(err, os.ErrNotExist) {
		data, err = initializeSettings(store, path)
	}
	if err != nil {
		if lines := errs.Diagnostics(err); len(lines) == 1 {
			return locale.English, errs.Wrapf(err, "%s %q: %s", locale.Startup("read settings"), path, lines[0].String())
		}
		return locale.English, errs.Wrapf(err, "%s %q", locale.Startup("read settings"), path)
	}
	prefs := &preferences{Language: "zh-CN"}
	if err := json.Unmarshal(data, &prefs); err != nil {
		return locale.English, errs.Wrapf(err, "%s %q", locale.Startup("invalid settings JSON"), path)
	}
	if prefs == nil {
		return locale.English, errs.Newf("%s: %q", locale.Startup("settings must be a JSON object"), path)
	}
	lang, err := locale.Select(prefs.Language)
	if err != nil {
		return locale.English, errs.Wrapf(err, "%s: %s", path, err.Error())
	}
	return lang, nil
}

func readSettings(path string) ([]byte, error) {
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if !dir.IsDir() {
		return nil, errs.New(locale.Startup("settings directory must not be a symlink"))
	}
	file, err := os.OpenFile(path, syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() {
		return nil, errs.New(locale.Startup("settings must be a regular file"))
	}
	const maxSettingsBytes = 64 << 10
	data, err := io.ReadAll(io.LimitReader(file, maxSettingsBytes+1))
	if len(data) > maxSettingsBytes {
		return nil, errs.New(locale.Startup("settings exceed 64 KiB"))
	}
	return data, err
}

func initializeSettings(store interface{ WithLock(func() error) error }, path string) ([]byte, error) {
	root := filepath.Dir(path)
	// 默认库与设置共用目录。发布设置时加锁，防止恢复操作同时替换目录。
	var data []byte
	err := store.WithLock(func() error {
		current, err := readSettings(path)
		if !errors.Is(err, os.ErrNotExist) {
			data = current
			return err
		}
		if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		file, err := os.CreateTemp(root, ".kswitch-settings-")
		if err != nil {
			return err
		}
		defer os.Remove(file.Name())
		_, writeErr := io.WriteString(file, defaultSettings)
		if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
			return err
		}
		// 发布完整的设置文件，不覆盖已有偏好。
		if err := os.Link(file.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := errors.Join(localfs.SyncDirectory(root), localfs.SyncDirectory(filepath.Dir(root))); err != nil {
			return err
		}
		data, err = readSettings(path)
		return err
	})
	return data, err
}
