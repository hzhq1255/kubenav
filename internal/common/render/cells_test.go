package render

import "testing"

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
