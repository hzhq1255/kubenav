package terminal

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/localfs"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/rivo/uniseg"
)

type pathCompletion struct {
	value       string
	candidates  []string
	unavailable bool
	more        bool
}

const pathCandidateLimit = 16

type pathCompleter struct {
	slot chan struct{}
	scan func(context.Context, string) pathCompletion
}

func newPathCompleter(scan func(context.Context, string) pathCompletion) *pathCompleter {
	return &pathCompleter{make(chan struct{}, 1), scan}
}

var localPathCompleter = newPathCompleter(scanLocalPath)

type pathRequest struct {
	result <-chan pathCompletion
	cancel context.CancelFunc
}

func (r *pathRequest) discard() {
	if r.cancel != nil {
		r.cancel()
		*r = pathRequest{}
	}
}

func (r *pathRequest) take() (pathCompletion, bool) {
	select {
	case value, ok := <-r.result:
		r.discard()
		return value, ok
	default:
		return pathCompletion{}, false
	}
}

func (c *pathCompleter) start(parent context.Context, value string, wake func()) pathRequest {
	select {
	case c.slot <- struct{}{}:
	default:
		return pathRequest{}
	}
	ctx, cancel := context.WithCancel(parent)
	result := make(chan pathCompletion, 1)
	go func() {
		defer close(result)
		// 慢挂载上的系统调用可能暂时无法中断；离开界面不等它，
		// 但直到它返回前都不再发起一次扫描，即使另开一个弹窗。
		found := c.scan(ctx, value)
		<-c.slot
		if ctx.Err() == nil {
			result <- found
			if wake != nil && ctx.Err() == nil {
				wake()
			}
		}
	}()
	return pathRequest{result, cancel}
}

func pathLookupBusy(lang locale.Language) tuiNote {
	return tuiNote{tuiCopy(lang, "A directory lookup is still running. Try Tab again.", "仍在读取目录，请稍后再按 Tab。"), uiPlain}
}

func safePathText(value string) bool {
	return utf8.ValidString(value) && display(value) == value
}

// 查找只展开家目录前缀。目录和补完结果均不 Clean，以保留软链后 .. 的含义。
func scanLocalPath(ctx context.Context, value string) pathCompletion {
	result := pathCompletion{value: value}
	if !safePathText(value) {
		result.unavailable = true
		return result
	}
	if value == "~" {
		result.value = "~/"
		return result
	}
	dir, prefix := filepath.Split(value)
	lookup := dir
	if lookup == "" {
		lookup = "."
	} else if strings.HasPrefix(lookup, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			result.unavailable = true
			return result
		}
		lookup, err = localfs.Absolute(home, lookup)
		if err != nil {
			result.unavailable = true
			return result
		}
	}
	directory, err := os.Open(lookup)
	if err != nil {
		result.unavailable = true
		return result
	}
	defer directory.Close()
	common := ""
	for ctx.Err() == nil {
		entries, err := directory.ReadDir(64)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return pathCompletion{value: value}
			}
			name := entry.Name()
			// 裸 ~ 留给家目录；当前目录中的同名条目可用 ./~ 查找。
			if (value == "" && name == "~") || !strings.HasPrefix(name, prefix) || !safePathText(name) ||
				(strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".")) {
				continue
			}
			isDir := entry.IsDir()
			if entry.Type()&os.ModeSymlink != 0 {
				// 只看类型，不打开候选文件。串接保留中间的原始路径分量。
				info, err := os.Stat(strings.TrimSuffix(lookup, "/") + "/" + name)
				isDir = err == nil && info.IsDir()
			}
			if isDir {
				name += "/"
			}
			if len(result.candidates) == 0 {
				common = name
			}
			for len(common) > len(prefix) && !strings.HasPrefix(name, common) {
				_, size := utf8.DecodeLastRuneInString(common)
				common = common[:len(common)-size]
			}
			// 公共前缀考虑所有匹配；只保留排序靠前的候选用于显示。
			i, _ := slices.BinarySearch(result.candidates, name)
			if len(result.candidates) < pathCandidateLimit {
				result.candidates = slices.Insert(result.candidates, i, name)
			} else {
				result.more = true
				if i < pathCandidateLimit {
					copy(result.candidates[i+1:], result.candidates[i:])
					result.candidates[i] = name
				}
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return pathCompletion{value: value, unavailable: true}
		}
	}
	if len(result.candidates) == 1 {
		result.value = dir + result.candidates[0]
		result.candidates = nil
	} else if len(result.candidates) > 1 {
		// 多个字面 ~ 开头的名称也不能补出裸 ~，否则下一次 Tab 会转去家目录。
		if value != "" || common != "~" {
			result.value = dir + common
		}
	}
	return result
}

func (c pathCompletion) feedback(lang locale.Language, previous string) tuiNote {
	switch {
	case c.unavailable:
		return tuiNote{tuiCopy(lang, "Cannot list this local directory. Check the path and try Tab again.", "无法列出此本地目录。请检查路径，再按 Tab。"), uiWarning}
	case c.more:
		return tuiNote{tuiCopy(lang, "Some matches are not shown. Type more to narrow.", "仅显示部分匹配项，请继续输入以缩小范围。"), uiPlain}
	case len(c.candidates) > 0:
		return tuiNote{tuiCopy(lang, "Matches · type more to narrow", "匹配项 · 继续输入以缩小范围"), uiPlain}
	case c.value == previous:
		return tuiNote{tuiCopy(lang, "No further matches.", "没有更多匹配项。"), uiPlain}
	default:
		return tuiNote{}
	}
}

func unsafePathNote(lang locale.Language) tuiNote {
	return tuiNote{tuiCopy(lang, "That input contains characters this path field cannot accept.", "输入包含此路径字段不接受的字符。"), uiWarning}
}

// 文件名用引号标出边界，按字素硬折行，不吞掉文件名中的空格。
func pathCandidateLines(name string, width int) []string {
	lines := []string{}
	var line strings.Builder
	used := 0
	width = max(2, width-render.Width(uiIndent))
	g := uniseg.NewGraphemes(strconv.Quote(name))
	for g.Next() {
		w := g.Width()
		if used+w > width {
			lines = append(lines, uiIndent+line.String())
			line.Reset()
			used = 0
		}
		line.WriteString(g.Str())
		used += w
	}
	return append(lines, uiIndent+line.String())
}
