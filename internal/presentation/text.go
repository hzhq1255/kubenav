package presentation

import (
	"os"
	"strings"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
)

const (
	Narrow = 72
	Wide   = 112
	Indent = "  "
)

type Role uint8

const (
	Plain Role = iota
	Heading
	Focus
	Success
	Warning
	Failure
	Decoration
)

type Note struct {
	Text string
	Role Role
}

func PlainColors() bool {
	_, disabled := os.LookupEnv("NO_COLOR")
	return disabled || os.Getenv("TERM") == "dumb"
}

func Wrap(text string, width int) []string {
	width = max(2, width)
	var lines []string
	for {
		line, rest := render.Split(text, width)
		lines = append(lines, line)
		if rest == "" {
			return lines
		}
		text = rest
	}
}

func Bilingual(lang locale.Language, en, zh string) string {
	if lang == locale.SimplifiedChinese {
		return zh
	}
	return en
}

// 避免文件名、远端数据或元数据中的控制字符影响终端。
func Display(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '�'
		}
		return r
	}, value)
}
