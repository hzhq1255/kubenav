package completion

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
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/uniseg"
)

type PathCompletion struct {
	Value       string
	Candidates  []string
	Unavailable bool
	More        bool
}

const pathCandidateLimit = 16

type PathCompleter struct {
	slot chan struct{}
	scan func(context.Context, string) PathCompletion
}

func NewPathCompleter(scan func(context.Context, string) PathCompletion) *PathCompleter {
	return &PathCompleter{make(chan struct{}, 1), scan}
}

var localPathCompleter = NewPathCompleter(ScanLocalPath)

// LocalPathCompleter 让 CLI 和全屏弹窗共用同一个扫描名额。
func LocalPathCompleter() *PathCompleter { return localPathCompleter }

type PathRequest struct {
	result <-chan PathCompletion
	cancel context.CancelFunc
}

// Active 表示请求仍等待调用方取走结果或取消。
func (r PathRequest) Active() bool { return r.result != nil }

func (r *PathRequest) Discard() {
	if r.cancel != nil {
		r.cancel()
		*r = PathRequest{}
	}
}

func (r *PathRequest) Take() (PathCompletion, bool) {
	select {
	case value, ok := <-r.result:
		r.Discard()
		return value, ok
	default:
		return PathCompletion{}, false
	}
}

func (c *PathCompleter) Start(parent context.Context, value string, wake func()) PathRequest {
	select {
	case c.slot <- struct{}{}:
	default:
		return PathRequest{}
	}
	ctx, cancel := context.WithCancel(parent)
	result := make(chan PathCompletion, 1)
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
	return PathRequest{result, cancel}
}

func PathLookupBusy(lang locale.Language) presentation.Note {
	return presentation.Note{Text: presentation.Bilingual(lang, "A directory lookup is still running. Try Tab again.", "仍在读取目录，请稍后再按 Tab。"), Role: presentation.Plain}
}

func SafePathText(value string) bool {
	return utf8.ValidString(value) && presentation.Display(value) == value
}

// 查找只展开家目录前缀。目录和补完结果均不 Clean，以保留软链后 .. 的含义。
func ScanLocalPath(ctx context.Context, value string) PathCompletion {
	result := PathCompletion{Value: value}
	if !SafePathText(value) {
		result.Unavailable = true
		return result
	}
	if value == "~" {
		result.Value = "~/"
		return result
	}
	dir, prefix := filepath.Split(value)
	lookup := dir
	if lookup == "" {
		lookup = "."
	} else if strings.HasPrefix(lookup, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			result.Unavailable = true
			return result
		}
		lookup, err = localfs.Absolute(home, lookup)
		if err != nil {
			result.Unavailable = true
			return result
		}
	}
	directory, err := os.Open(lookup)
	if err != nil {
		result.Unavailable = true
		return result
	}
	defer directory.Close()
	common := ""
	for ctx.Err() == nil {
		entries, err := directory.ReadDir(64)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return PathCompletion{Value: value}
			}
			name := entry.Name()
			// 裸 ~ 留给家目录；当前目录中的同名条目可用 ./~ 查找。
			if (value == "" && name == "~") || !strings.HasPrefix(name, prefix) || !SafePathText(name) ||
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
			if len(result.Candidates) == 0 {
				common = name
			}
			for len(common) > len(prefix) && !strings.HasPrefix(name, common) {
				_, size := utf8.DecodeLastRuneInString(common)
				common = common[:len(common)-size]
			}
			// 公共前缀考虑所有匹配；只保留排序靠前的候选用于显示。
			i, _ := slices.BinarySearch(result.Candidates, name)
			if len(result.Candidates) < pathCandidateLimit {
				result.Candidates = slices.Insert(result.Candidates, i, name)
			} else {
				result.More = true
				if i < pathCandidateLimit {
					copy(result.Candidates[i+1:], result.Candidates[i:])
					result.Candidates[i] = name
				}
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return PathCompletion{Value: value, Unavailable: true}
		}
	}
	if len(result.Candidates) == 1 {
		result.Value = dir + result.Candidates[0]
		result.Candidates = nil
	} else if len(result.Candidates) > 1 {
		// 多个字面 ~ 开头的名称也不能补出裸 ~，否则下一次 Tab 会转去家目录。
		if value != "" || common != "~" {
			result.Value = dir + common
		}
	}
	return result
}

func (c PathCompletion) Feedback(lang locale.Language, previous string) presentation.Note {
	switch {
	case c.Unavailable:
		return presentation.Note{Text: presentation.Bilingual(lang, "Cannot list this local directory. Check the path and try Tab again.", "无法列出此本地目录。请检查路径，再按 Tab。"), Role: presentation.Warning}
	case c.More:
		return presentation.Note{Text: presentation.Bilingual(lang, "Some matches are not shown. Type more to narrow.", "仅显示部分匹配项，请继续输入以缩小范围。"), Role: presentation.Plain}
	case len(c.Candidates) > 0:
		return presentation.Note{Text: presentation.Bilingual(lang, "Matches · type more to narrow", "匹配项 · 继续输入以缩小范围"), Role: presentation.Plain}
	case c.Value == previous:
		return presentation.Note{Text: presentation.Bilingual(lang, "No further matches.", "没有更多匹配项。"), Role: presentation.Plain}
	default:
		return presentation.Note{}
	}
}

func UnsafePathNote(lang locale.Language) presentation.Note {
	return presentation.Note{Text: presentation.Bilingual(lang, "That input contains characters this path field cannot accept.", "输入包含此路径字段不接受的字符。"), Role: presentation.Warning}
}

// 文件名用引号标出边界，按字素硬折行，不吞掉文件名中的空格。
func PathCandidateLines(name string, width int) []string {
	lines := []string{}
	var line strings.Builder
	used := 0
	width = max(2, width-render.Width(presentation.Indent))
	g := uniseg.NewGraphemes(strconv.Quote(name))
	for g.Next() {
		w := g.Width()
		if used+w > width {
			lines = append(lines, presentation.Indent+line.String())
			line.Reset()
			used = 0
		}
		line.WriteString(g.Str())
		used += w
	}
	return append(lines, presentation.Indent+line.String())
}
