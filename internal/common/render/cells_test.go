package render

import (
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestSimpleCellWidth(t *testing.T) {
	for _, bounds := range [][2]rune{{' ', '~'}, {'\u4e00', '\u9fff'}} {
		for r := bounds[0]; r <= bounds[1]; r++ {
			value := string(r)
			if Width(value) != uniseg.StringWidth(value) {
				t.Fatalf("width mismatch for %U", r)
			}
		}
	}
}

func TestClipMatchesGraphemeBoundaries(t *testing.T) {
	for _, value := range []string{"", " aZ09!~ ", "prod-0123456789", "a\r\nb\tc\x7f", "华东-蓝区01", "华东e\u0301-蓝区", "字\U000e0100-9", "👩🏾‍💻🇨🇳👍️#️⃣", "x\u200b界✓", "abc\xffz"} {
		var clusters []string
		g := uniseg.NewGraphemes(value)
		for g.Next() {
			clusters = append(clusters, g.Str())
		}
		total := uniseg.StringWidth(value)
		if Width(value) != total {
			t.Fatalf("width %q: %d != %d", value, Width(value), total)
		}
		for _, dots := range []string{"…", "...", "", "宽"} {
			for width := 1; width <= total+1; width++ {
				for _, middle := range []bool{false, true} {
					want := value
					room := width - uniseg.StringWidth(dots)
					if total > width && room < 0 {
						want = strings.Repeat(".", width)
					} else if total > width {
						right := 0
						if middle {
							right = room / 3
						}
						head, tail := "", ""
						for _, part := range clusters {
							if uniseg.StringWidth(head+part) > room-right {
								break
							}
							head += part
						}
						if middle {
							for i := len(clusters) - 1; i >= 0; i-- {
								if uniseg.StringWidth(clusters[i]+tail) > right {
									break
								}
								tail = clusters[i] + tail
							}
						}
						want = head + dots + tail
					}
					if got := Clip(value, width, middle, dots); got != want {
						t.Fatalf("%q width=%d middle=%t dots=%q: %q != %q", value, width, middle, dots, got, want)
					}
				}
			}
		}
	}
}

func TestCellBoundaries(t *testing.T) {
	const prefix = "试e\u0301"
	if Width(prefix) != 3 || Clip(prefix+"尾部", 4, false, "…") != prefix+"…" {
		t.Fatal("宽字符和组合字符必须保持完整")
	}
	if head, tail := Split(prefix+"  tail", 4); head != prefix || tail != "tail" {
		t.Fatalf("按词折行: %q / %q", head, tail)
	}
	if head, tail := SplitLine(prefix+"  tail", 4, false); head != prefix+" " || tail != " tail" {
		t.Fatalf("原样折行: %q / %q", head, tail)
	}
}
