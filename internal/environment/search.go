package environment

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// SearchMode 区分命令查询与选定候选范围内的交互筛选。精确目标解析仍由 Candidates / ExactID 负责。
type SearchMode uint8

const (
	CatalogSearch SearchMode = iota
	PickerSearch
)

func SearchWords(query string) []string { return strings.Fields(strings.ToLower(query)) }

func (mode SearchMode) Matches(item Item, words []string) bool {
	if len(words) == 0 {
		return true
	}
	fields := []string{item.Name, item.Group, item.ID}
	if mode == PickerSearch {
		fields = []string{item.Name, item.Group, item.Server, item.Context, item.User, item.Namespace}
	}
	for _, word := range words {
		match := func(value string) bool { return mode.MatchText(value, word) }
		if !slices.ContainsFunc(fields, match) && !slices.ContainsFunc(item.Tags, match) {
			return false
		}
	}
	return true
}

func (mode SearchMode) MatchText(value, word string) bool {
	return mode.match(strings.ToLower(value), strings.ToLower(word), nil)
}

// Hits 仅对需要绘制的字段收集原文字符位置，筛选整库时无需分配位置表。
func (mode SearchMode) Hits(value string, words []string) []bool {
	if len(words) == 0 || value == "" {
		return nil
	}
	lower := strings.ToLower(value)
	hits := make([]bool, utf8.RuneCountInString(lower))
	for _, word := range words {
		mode.match(lower, strings.ToLower(word), hits)
	}
	return hits
}

func (mode SearchMode) match(value, word string, hits []bool) bool {
	if word == "" {
		return true
	}
	if mode == PickerSearch {
		matched := false
		for pos := 0; ; {
			offset := strings.Index(value, word)
			if offset < 0 || hits == nil {
				return matched || offset >= 0
			}
			matched = true
			pos += utf8.RuneCountInString(value[:offset])
			for j := range utf8.RuneCountInString(word) {
				hits[pos+j] = true
			}
			// 只前进一个字符，保留重叠命中。
			_, size := utf8.DecodeRuneInString(value[offset:])
			value = value[offset+size:]
			pos++
		}
	}
	var positions []int
	wanted := []rune(word)
	i := 0
	for _, r := range value {
		if r == wanted[0] {
			if hits != nil {
				positions = append(positions, i)
			}
			wanted = wanted[1:]
			if len(wanted) == 0 {
				for _, pos := range positions {
					hits[pos] = true
				}
				return true
			}
		}
		i++
	}
	return false
}
