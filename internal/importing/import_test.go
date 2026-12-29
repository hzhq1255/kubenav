package importing_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestImportDuplicateAfterExternalEdit(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		t.Run(fmt.Sprintf("refresh=%t", refresh), func(t *testing.T) {
			f := newRefreshFixture(t)
			// 使用待导入来源本身的规范化结果，排除 YAML 格式差异。
			data := []byte(strings.Replace(refreshYAML, "old.invalid", "another.invalid", 1))
			canonical := canonicalRefreshConfig(t, "another.invalid")
			path := filepath.Join(filepath.Dir(f.store.Root), "third.yaml")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			draft := importing.NewImportDraft()
			f.addSource(t, draft, path)
			if refresh {
				f.addSource(t, draft, f.target.Source.Locator)
			}
			stale, _, err := f.importer.PlanImport(draft, refresh)
			if err != nil || stale.Items()[0].Action != importing.ImportAdd {
				t.Fatalf("初始预览未新增: %v", err)
			}
			if err := os.WriteFile(f.store.Path(f.other.ID), canonical, 0600); err != nil {
				t.Fatal(err)
			}
			before := f.state(t)
			plan, _, err := f.importer.PlanImport(draft, refresh)
			if err != nil {
				t.Fatal(err)
			}
			item := plan.Items()[0]
			if item.Action != importing.ImportSkip || item.Reason != importing.ImportIdentical || item.ExistingID != f.other.ID {
				t.Error("未按另一来源的实际受管摘要跳过重复配置")
			}
			if result, err := stale.Commit(); len(result.IDs) != 0 || err == nil {
				t.Fatalf("未拒绝过期新增: %d, %v", len(result.IDs), err)
			}
			if !reflect.DeepEqual(before, f.state(t)) {
				t.Fatal("预览或过期提交改变了库")
			}
			want := 0
			if refresh {
				want = 1
			}
			if result, err := plan.Commit(); len(result.IDs) != want || err != nil {
				t.Fatalf("确认时重复导入或遗漏同来源刷新: %d, %v", len(result.IDs), err)
			}
			after := f.state(t)
			if len(after.entries) != 2 || after.disk[f.other.ID] != storage.Digest(canonical) {
				t.Fatal("重复新增或改写了另一来源")
			}
			for _, e := range after.entries {
				if e.ID == f.other.ID && !reflect.DeepEqual(e, f.other) {
					t.Fatal("不应接管另一来源的目录摘要或清除历史")
				}
			}
		})
	}
}
