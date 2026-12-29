package activation

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/localfs"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func replaceDefault(path, target string) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		// 原子创建软链接；如果其他进程在 Lstat 之后创建了文件，不会覆盖它。
		if err := os.Symlink(target, path); err != nil {
			return err
		}
		return syncDefault(path)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return errors.New("default kubeconfig is not a symlink; preserve or move it yourself before switching")
	}
	if samePath(path, target) {
		return syncDefault(path)
	}
	id, err := storage.NewID()
	if err != nil {
		return err
	}
	link := filepath.Join(parent, ".kswitch-link-"+id)
	if err := os.Symlink(target, link); err != nil {
		return err
	}
	defer os.Remove(link)
	info, err = os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return errors.New("default kubeconfig changed to a non-symlink; refusing to overwrite")
	}
	if err := os.Rename(link, path); err != nil {
		return err
	}
	return syncDefault(path)
}

// 删除旧的全局目标前，先持久化默认软链接及 .kube 目录项。
// 即使 .kube 不存在，也要同步 HOME。
func syncDefault(path string) error {
	parent := filepath.Dir(path)
	if err := localfs.SyncDirectory(parent); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return localfs.SyncDirectory(filepath.Dir(parent))
}

func resolvedPath(path string) string {
	if path == "" {
		return ""
	}
	// 先解析软链接，再转绝对路径。filepath.Abs 会提前消去 symlink/..，
	// 而 client-go 打开原路径时由操作系统逐段解析。
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		absolute, _ := filepath.Abs(resolved)
		return absolute
	}
	if target, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(target) {
			prefix, _ := filepath.Split(path)
			target = prefix + target
		}
		path = target
	}
	parent, base := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		absolute, _ := filepath.Abs(filepath.Join(resolved, base))
		return absolute
	}
	return ""
}

func samePath(first, second string) bool {
	origin := resolvedPath(first)
	return origin != "" && origin == resolvedPath(second)
}

func (w activation) managedOrigin(path string) string {
	return w.store.IDForPath(resolvedPath(path))
}

func (w activation) DefaultID() string { return w.managedOrigin(w.defaultPath()) }

// DefaultReferences 在默认锁和库锁内检查刷新替换的目录项。独立硬链接会保留旧内容，
// 即使它当前与受管文件共用 inode，刷新也不会影响它。
func (w activation) DefaultReferences(id string) (bool, error) {
	path, target := w.defaultPath(), w.store.Path(id)
	// 刷新目标已经验证存在，缺失或悬空的默认入口不会引用它。
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	dir, err := os.Stat(filepath.Dir(resolved))
	if err != nil {
		return false, err
	}
	managedDir, err := os.Stat(filepath.Dir(target))
	if err != nil {
		return false, err
	}
	name, managedName := filepath.Base(resolved), filepath.Base(target)
	if !os.SameFile(dir, managedDir) || !strings.EqualFold(name, managedName) {
		return false, nil
	}
	if name == managedName {
		return true, nil
	}
	// 两种拼写都可打开时，区分大小写的卷上仍可能存在两个仅大小写不同的硬链接。
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		return false, err
	}
	var matches int
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), managedName) {
			matches++
		}
	}
	if matches == 0 {
		return false, os.ErrNotExist
	}
	return matches == 1, nil
}

func (w activation) defaultPath() string { return w.defaultConfig }

func (w activation) defaultLock(fn func() error) error {
	// 全局锁不使用库锁的 .lock 后缀，避免路径重合。
	return storage.Lock(w.guard, fn)
}
