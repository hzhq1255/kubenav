package localfs

import (
	"os"
	"path/filepath"
	"strings"
)

// ResolveDir 先由内核检查原路径能否逐段遍历，再确认解析后的目录仍是同一个。
func ResolveDir(dir string) (string, error) {
	original, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	actual, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !actual.IsDir() || !os.SameFile(original, actual) {
		return "", os.ErrInvalid
	}
	return resolved, nil
}

// Absolute 只补足路径前缀，软链后的 .. 留给文件系统解析。
func Absolute(home, path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		path = home + path[1:]
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return wd + "/" + path, nil
}
