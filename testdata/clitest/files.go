package clitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Put 在临时目录中准备测试文件。
func Put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
