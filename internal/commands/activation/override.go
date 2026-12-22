package activation

import "path/filepath"

// OverridesDefault 只比较文件身份。混合来源是否改变实际 context 需要合并配置，
// 切换后的提示不为此读取外部凭据或接管其他受管文件。
func OverridesDefault(env, target string) bool {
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
	}
	return !found
}
