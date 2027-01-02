package presentation

import (
	"fmt"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
)

// ResolveNameConflicts 复查加后缀后的显示值，直到不再产生新冲突。
// key 只包含用户可见的信息；number 使用调用方的稳定顺序，不能从标记反推目标。
func ResolveNameConflicts(size int, key func(int) string, number func(int)) {
	numbered := make([]bool, size)
	seen := make(map[string]int, size)
	for {
		clear(seen)
		changed := false
		for i := range size {
			value := key(i)
			first, exists := seen[value]
			if !exists {
				seen[value] = i
				continue
			}
			for _, row := range [...]int{first, i} {
				if !numbered[row] {
					number(row)
					numbered[row], changed = true, true
				}
			}
		}
		if !changed {
			return
		}
	}
}

func NumberedName(name string, width, index int, middle bool) (string, string) {
	suffix := fmt.Sprintf(" #%d", index+1)
	return render.Clip(name, width-render.Width(suffix), middle, "…") + suffix, suffix
}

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
