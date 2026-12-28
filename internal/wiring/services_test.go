package wiring

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewPreservesSessionMarkerAndDefersLibraryAccess(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "library")
	t.Setenv("HOME", home)
	t.Setenv("KUBECONFIG", "")
	t.Setenv("KUBENAV_SESSION", "")
	local, err := New(home, root)
	if err != nil || !local.Local {
		t.Fatalf("空标记不能降级为全局：%v", err)
	}
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
	global, err := New(home, root)
	if err != nil || global.Local {
		t.Fatalf("缺少标记时应使用全局入口：%v", err)
	}
	if files, err := os.ReadDir(home); err != nil || len(files) != 0 {
		t.Fatalf("组装时不应创建配置库或锁：%v %v", files, err)
	}
	if scope, err := global.Runtime.Scope(); err != nil || scope != "global" {
		t.Fatalf("全局作用域：%q %v", scope, err)
	}
	if scope, err := local.Runtime.Scope(); err == nil || scope != "" {
		t.Fatalf("空标记应保留冲突：%q %v", scope, err)
	}
}

func TestNewRejectsInvalidRoot(t *testing.T) {
	if _, err := New(t.TempDir(), ""); err == nil || err.Error() != "library root is empty" {
		t.Fatalf("无效库路径错误：%v", err)
	}
}
