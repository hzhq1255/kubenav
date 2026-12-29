package importing

import (
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestImportActionPlansWrite(t *testing.T) {
	for _, tc := range []struct {
		action ImportAction
		want   bool
	}{
		{ImportAdd, true},
		{ImportSkip, false},
		{ImportRefresh, true},
		{ImportUnchanged, false},
	} {
		if got := tc.action.PlansWrite(); got != tc.want {
			t.Errorf("action %d: PlansWrite() = %t, want %t", tc.action, got, tc.want)
		}
	}
}

func TestImportPrefersExactSourceBeforeCleanAlias(t *testing.T) {
	clean := model.Source{Kind: "file", Locator: "/root/config"}
	exact := model.Source{Kind: "file", Locator: "/root/link/../config"}
	items := []importCandidate{{Source: clean, ExactSource: exact, Context: "shared", Digest: "new"}}
	entries := []model.Entry{
		{ID: "a", Source: clean, Context: "shared", Digest: "new"},
		{ID: "b", Source: exact, Context: "shared", Digest: "old"},
	}
	entries[1].Source.Locator = "/root/./link//../config"
	if got, err := planImport(items, entries, true); err != nil || got[0].ID != "b" || got[0].Action != ImportRefresh {
		t.Fatalf("exact source lost to earlier alias with identical content: %+v, %v", got, err)
	}
	entries[1].Context = "different"
	if got, err := planImport(items, entries, true); err != nil || got[0].ID != "a" || got[0].Action != ImportRefresh {
		t.Fatalf("old clean source not matched for shared context: %+v, %v", got, err)
	}
}

func TestImportRejectsAmbiguousSourceSpellings(t *testing.T) {
	a := model.Source{Kind: "ssh", Locator: "mock", Path: "../current/config"}
	b := model.Source{Kind: "ssh", Locator: "mock", Path: ".././current//config"}
	entries := []model.Entry{{ID: "a", Source: a, Context: "shared"}, {ID: "b", Source: b, Context: "shared"}}
	if got, err := planImport([]importCandidate{{Source: a, Context: "shared"}}, entries, true); err == nil || len(got) != 0 {
		t.Fatal("ambiguous source selected a refresh target")
	}
}

func TestImportUsesSourceAndContextBeforeIdenticalContents(t *testing.T) {
	source := model.Source{Kind: "file", Locator: "/source"}
	existing := []model.Entry{
		{ID: "original", Source: source, Context: "shared", Digest: "before"},
		{ID: "copy", Source: model.Source{Kind: "file", Locator: "/copy"}, Context: "shared", Digest: "after"},
	}
	item := importCandidate{Source: source, Context: "shared", Digest: "after", Server: "https://test.example.invalid"}
	for _, tc := range []struct {
		refresh bool
		want    importDecision
	}{
		{false, importDecision{ImportUnchanged, ImportRequiresRefresh, "original", "before"}},
		{true, importDecision{ImportRefresh, ImportKeepMetadata, "original", "before"}},
	} {
		if got, err := planImport([]importCandidate{item}, existing, tc.refresh); err != nil || got[0] != tc.want {
			t.Fatalf("refresh=%t: got %+v, %v, want %+v", tc.refresh, got, err, tc.want)
		}
	}
}
