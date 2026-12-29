package importing_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/importing"
)

func TestRefreshDefaultDirectoryEntry(t *testing.T) {
	for _, kind := range []string{"symlink", "case-root", "case-file", "hardlink", "hardlink-same-name"} {
		t.Run(kind, func(t *testing.T) {
			f := newRefreshFixture(t)
			home := filepath.Dir(f.store.Root)
			path := f.store.Path(f.target.ID)
			global := filepath.Join(home, ".kube", "config")
			if err := os.Mkdir(filepath.Dir(global), 0700); err != nil {
				t.Fatal(err)
			}
			alias := path
			want := true
			switch kind {
			case "symlink":
				alias = filepath.Join(home, "link")
				if err := os.Symlink(path, alias); err != nil {
					t.Fatal(err)
				}
			case "case-root", "case-file":
				if kind == "case-root" {
					alias = filepath.Join(home, "LIBRARY", "configs", filepath.Base(path))
				} else {
					alias = filepath.Join(filepath.Dir(path), strings.ToUpper(filepath.Base(path)))
				}
				if _, err := os.Stat(alias); errors.Is(err, os.ErrNotExist) {
					// 区分大小写的卷上，大小写不同的目录项即使硬链接到同一文件，也不随刷新替换。
					want = false
					if err := os.MkdirAll(filepath.Dir(alias), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.Link(path, alias); err != nil {
						t.Fatal(err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				t.Logf("大小写别名引用同一目录项: %t", want)
			case "hardlink", "hardlink-same-name":
				want = false
				alias = filepath.Join(filepath.Dir(path), "unrelated.yaml")
				if kind == "hardlink-same-name" {
					alias = filepath.Join(home, filepath.Base(path))
				}
				if err := os.Link(path, alias); err != nil {
					t.Fatal(err)
				}
			}
			batch, selected := f.plans(t)
			if err := os.Symlink(alias, global); err != nil {
				t.Fatal(err)
			}
			_, current := f.plans(t)
			if current.Items()[0].Refresh.GlobalDefault != want {
				t.Fatalf("预览全局默认影响应为 %t", want)
			}
			before := f.state(t)
			if want {
				for _, plan := range []importing.ImportPlan{batch, selected} {
					if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil {
						t.Fatalf("切换默认入口后仍提交: %d, %v", len(result.IDs), err)
					}
				}
				if !reflect.DeepEqual(before, f.state(t)) {
					t.Fatal("过期计划写入了配置库")
				}
			} else if result, err := batch.Commit(); len(result.IDs) != 1 || err != nil {
				t.Fatalf("无关硬链接阻止了刷新: %d, %v", len(result.IDs), err)
			}
		})
	}
}

func TestRefreshDanglingDefault(t *testing.T) {
	f := newRefreshFixture(t)
	global := filepath.Join(filepath.Dir(f.store.Root), ".kube", "config")
	if err := os.Mkdir(filepath.Dir(global), 0700); err != nil {
		t.Fatal(err)
	}
	const missing = "../missing-external.yaml"
	if err := os.Symlink(missing, global); err != nil {
		t.Fatal(err)
	}
	batch, _ := f.plans(t)
	if batch.Items()[0].Refresh.GlobalDefault {
		t.Fatal("悬空软链不应引用刷新目标")
	}
	if result, err := batch.Commit(); err != nil || len(result.IDs) != 1 {
		t.Fatalf("悬空默认入口阻止了正常刷新: %d, %v", len(result.IDs), err)
	}
	if dest, err := os.Readlink(global); err != nil || dest != missing {
		t.Fatalf("刷新改动了悬空默认入口: %v", err)
	}
	batch, selected := f.plans(t)
	if _, err := f.runtime.SwitchDefault(activation.SwitchTarget{ID: f.target.ID}); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	for _, plan := range []importing.ImportPlan{batch, selected} {
		if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil || !strings.Contains(err.Error(), "directory changed after preview") {
			t.Fatalf("悬空默认入口切换到目标后未拒绝旧计划: %d, %v", len(result.IDs), err)
		}
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("拒绝旧计划后库或默认入口发生变化")
	}
}

func TestRefreshDefaultResolutionFailure(t *testing.T) {
	f := newRefreshFixture(t)
	batch, selected := f.plans(t)
	global := filepath.Join(filepath.Dir(f.store.Root), ".kube", "config")
	if err := os.Mkdir(filepath.Dir(global), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("config", global); err != nil {
		t.Fatal(err)
	}
	before := f.state(t)
	if _, _, err := f.importer.PlanImport(f.draft(t), true); err == nil {
		t.Fatal("批量刷新忽略默认入口软链循环")
	}
	if _, _, err := f.importer.PlanRefresh(t.Context(), f.target.ID); err == nil {
		t.Fatal("按 ID 刷新忽略默认入口软链循环")
	}
	for _, plan := range []importing.ImportPlan{batch, selected} {
		if result, err := plan.Commit(); len(result.IDs) != 0 || err == nil {
			t.Fatalf("默认入口解析失败仍提交: %d, %v", len(result.IDs), err)
		}
	}
	if !reflect.DeepEqual(before, f.state(t)) {
		t.Fatal("默认入口解析失败后库或文件发生变化")
	}
}
