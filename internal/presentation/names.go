package presentation

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
)

// ClipNames 接收已经净化的显示名。只有不同名称尾截后相同时才保留末段。
// 调用方按各自的目录顺序处理重名和中截后仍相同的条目。
func ClipNames(names []string, width int) []string {
	shown := make([]string, len(names))
	first := make(map[string]int, len(names))
	conflicts := make(map[string]bool)
	for i, name := range names {
		shown[i] = render.Clip(name, width, false, "…")
		key := strings.TrimRight(shown[i], " ")
		if j, ok := first[key]; !ok {
			first[key] = i
		} else if names[j] != name {
			conflicts[key] = true
		}
	}
	for i, name := range names {
		if conflicts[strings.TrimRight(shown[i], " ")] {
			shown[i] = render.Clip(name, width, true, "…")
		}
	}
	return shown
}
