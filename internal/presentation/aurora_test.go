package presentation_test

import (
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func TestShortCatalogPadding(t *testing.T) {
	for _, tc := range []struct{ height, initial, visible, top, bottom int }{
		{30, 23, 23, 2, 5}, {60, 23, 23, 12, 25}, {60, 23, 18, 12, 30},
		{30, 80, 18, 0, 12}, {30, 80, 80, 0, 0}, {12, 18, 18, 0, 0},
	} {
		top, bottom := presentation.ListPadding(tc.height, tc.initial, tc.visible)
		if top != tc.top || bottom != tc.bottom {
			t.Errorf("%+v：实际留白 %d/%d", tc, top, bottom)
		}
	}
}

func TestVisibleMatches(t *testing.T) {
	for _, tc := range []struct {
		shown, raw, query, want string
		mode                    environment.SearchMode
	}{
		{"demo…", "demo-long #1", "#1", "demo…", environment.PickerSearch},
		{"demo… #1234567", "demo-long-name #1234567", "#123456", "demo… <#123456>7", environment.PickerSearch},
		{"prod…绿区", "production-绿区", "绿区", "prod…<绿区>", environment.PickerSearch},
		{"prod…绿区", "production-绿区", "p区", "<p>rod…绿<区>", environment.CatalogSearch},
		{"—", "", "—", "—", environment.PickerSearch},
		{"a�Bc", "a\nBc", "bc", "a�<Bc>", environment.PickerSearch},
		{"E\u0301华东", "E\u0301华东", "e 东", "<E\u0301>华<东>", environment.PickerSearch},
		{"https…:6443", "https://cluster:6443", "6443", "https…:<6443>", environment.PickerSearch},
		{"Alpha", "Alpha", "ap", "<A>l<p>ha", environment.CatalogSearch},
		{"Alpha", "Alpha", "ax", "Alpha", environment.CatalogSearch},
		{"Alpha", "Alpha", "ap", "Alpha", environment.PickerSearch},
		{"绿绿绿", "绿绿绿", "绿绿", "<绿绿绿>", environment.PickerSearch},
	} {
		hits := tc.mode.Hits(tc.raw, environment.SearchWords(tc.query))
		got := presentation.Highlight(tc.shown, tc.raw, hits, tc.shown == "https…:6443", func(part string, hit bool) string {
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
