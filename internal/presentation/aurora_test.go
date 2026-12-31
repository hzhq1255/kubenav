package presentation

import (
	"strings"
	"testing"
)

func TestVisibleMatches(t *testing.T) {
	for _, tc := range []struct {
		shown, raw, query, want string
		mode                    MatchMode
	}{
		{"demo…", "demo-long #1", "#1", "demo…", Substring},
		{"demo… #1234567", "demo-long-name #1234567", "#123456", "demo… <#123456>7", Substring},
		{"prod…绿区", "production-绿区", "绿区", "prod…<绿区>", Substring},
		{"prod…绿区", "production-绿区", "p区", "<p>rod…绿<区>", Subsequence},
		{"—", "", "—", "—", Substring},
		{"a�Bc", "a\nBc", "bc", "a�<Bc>", Substring},
		{"E\u0301华东", "E\u0301华东", "e 东", "<E\u0301>华<东>", Substring},
		{"https…:6443", "https://cluster:6443", "6443", "https…:<6443>", ServerOrigin},
		{"Alpha", "Alpha", "ap", "<A>l<p>ha", Subsequence},
		{"Alpha", "Alpha", "ax", "Alpha", Subsequence},
		{"Alpha", "Alpha", "ap", "Alpha", Substring},
	} {
		got := Highlight(tc.shown, tc.raw, strings.Fields(tc.query), tc.mode, func(part string, hit bool) string {
			if hit {
				return "<" + part + ">"
			}
			return part
		})
		if got != tc.want {
			t.Errorf("%q: %q != %q", tc.raw, got, tc.want)
		}
	}
}
