package presentation

import (
	"strings"
	"unicode"

	"github.com/hzhq1255/kubenav/internal/common/locale"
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
