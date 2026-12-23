package localfs

import (
	"os"
	"path/filepath"
	"strings"
)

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
