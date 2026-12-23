package activation

import (
	"os"
	"path/filepath"

	"github.com/hzhq1255/kubenav/internal/kube"
)

// OverridesDefault 不读取外部凭据。client-go 按入口所在目录而非软链目标目录解析相对引用。
func (w activation) OverridesDefault(env, target string, relative kube.RelativeReferences) bool {
	if env == "" {
		return false
	}
	found := false
	for _, path := range filepath.SplitList(env) {
		if path == "" {
			continue
		}
		found = true
		if same, err := references(path, target); err != nil || !same {
			return true
		}
		if relative != kube.NoRelativeReferences && !sameReferenceBase(path, w.defaultPath(), relative) {
			return true
		}
	}
	return !found
}

func sameReferenceBase(path, global string, relative kube.RelativeReferences) bool {
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return false
	}
	defaultBase := filepath.Dir(global)
	if base == defaultBase {
		return true
	}
	// 引用越出入口目录时，两个软链别名的字面父目录可能不同。
	if relative != kube.DirectoryRelative {
		return false
	}
	info, err := os.Stat(base)
	if err != nil || !info.IsDir() {
		return false
	}
	other, err := os.Stat(defaultBase)
	return err == nil && os.SameFile(info, other)
}
