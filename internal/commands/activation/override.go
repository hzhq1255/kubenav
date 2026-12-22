package activation

import "path/filepath"

// OverridesDefault 不读取外部凭据。client-go 按入口所在目录而非软链目标目录解析相对引用。
func (w activation) OverridesDefault(env, target string, relative bool) bool {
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
		if relative {
			base, err := filepath.Abs(filepath.Dir(path))
			if err != nil || base != filepath.Dir(w.defaultPath()) {
				return true
			}
		}
	}
	return !found
}
