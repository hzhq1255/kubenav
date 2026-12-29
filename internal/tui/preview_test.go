package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/rivo/tview"
)

func TestTUIStructuredPreviewKeepsFullValues(t *testing.T) {
	a := &terminalUI{backend: Backend{Lang: locale.English}, theme: tuiTheme{plain: true}}
	// 以不可分割的字素开头，确保换行后仍包含整个值和末尾。
	path := "/" + strings.Repeat("研发e\u0301", 20) + "/config.yaml"
	id := strings.Repeat("abc012", 15)
	source := importing.ImportSource{Kind: importing.SSHHost, Locator: "fixture.example"}
	importDoc := importDocument(locale.English, source, []importing.ImportItem{
		{Action: importing.ImportRefresh, Reason: importing.ImportKeepMetadata, ExistingID: id, Context: "testing",
			Metadata: model.Metadata{Name: "Mixed [red] name"}, Dependencies: []string{"external token file"},
			Refresh: importing.RefreshDiff{
				Source: model.Source{Kind: string(importing.SSHHost), Locator: "refresh-target.invalid", Path: path},
				Before: importing.RefreshConfig{Namespace: "default"},
				After:  importing.RefreshConfig{Namespace: "default", NamespaceImplicit: true}, ClearsHistory: true,
			}},
		{Action: importing.ImportSkip, Reason: importing.ImportSameBatch, Metadata: model.Metadata{Name: "Duplicate"}},
	}, []importing.ImportProblem{{Source: path, Context: "broken", Err: errors.New("invalid fixture")}})
	deleteDoc := removalDocument(locale.English, activation.RemovalPreview{Entry: model.Entry{ID: id, Name: "Target"}, Path: path, Copies: 1,
		References: []activation.Reference{{Path: "/known-reference"}, {Path: "/unknown-reference", Err: errors.New("check failed")}}}, true)
	restoreDoc := restoreDocument(locale.English, backup.RestorePreview{Target: path, Count: 7, Dependencies: map[string]int{"configured proxy": 2}})

	for _, tc := range []struct {
		doc  tuiDocument
		want []string
	}{
		{importDoc, []string{"refresh:", "Keeps the entry ID and management info.", "previous probe result", "external token file", "refresh-target.invalid",
			"Namespace before: default", "Namespace after: default (implicit)", "skip: Duplicate", "Invalid", "invalid fixture", "Mixed [red[] name"}},
		{deleteDoc, []string{"Global default: not referenced", "KUBECONFIG", "/known-reference", "/unknown-reference", "Other shells", "Active sessions will keep using"}},
		{restoreDoc, []string{"Entries: 7", "configured proxy: 2", "historical", "KUBECONFIG"}},
	} {
		for _, width := range []int{56, 76, 82} {
			value := a.documentText(tc.doc, width)
			for _, part := range tc.want {
				if !strings.Contains(value, part) && !strings.Contains(strings.Join(strings.Fields(value), " "), part) {
					t.Errorf("width %d: missing %q in %s", width, part, value)
				}
			}
			if !strings.Contains(strings.Join(strings.Fields(value), ""), path) {
				t.Errorf("width %d: full path lost in %s", width, value)
			}
			for _, line := range strings.Split(value, "\n") {
				if tview.TaggedStringWidth(line) > width {
					t.Errorf("width %d exceeded: %q", width, line)
				}
			}
		}
	}
}

func TestRemovalPreviewOmitsServerPath(t *testing.T) {
	env := isolate(t)
	const origin = "https://demo.example.invalid:6443"
	path := filepath.Join(env.home, "demo")
	data := config(origin+"/sensitive-marker", "test-token")
	put(t, path, data)
	invoke(t, "y\n", "import", "--no-edit", path)
	entry := entries(t, env.store)[0]
	a := newApp(env.home, env.store)
	a.lang = locale.English
	ui := &terminalUI{backend: a.tuiBackend(), theme: tuiTheme{plain: true}}
	for _, blocked := range []bool{false, true} {
		if blocked {
			invoke(t, "", "use", entry.ID)
		}
		plan, err := a.environment.PlanRemoval(entry.ID, "")
		if plan == nil || (err != nil) != blocked {
			t.Fatalf("blocked=%v: %v", blocked, err)
		}
		tui := ui.documentText(removalDocument(locale.English, plan.Preview(), !blocked), 120)
		for mode, text := range map[string]string{"TUI": tui} {
			if !strings.Contains(text, origin) || strings.Contains(text, "sensitive-marker") {
				t.Errorf("%s blocked=%v: 删除预览应仅显示 API 来源", mode, blocked)
			}
		}
		data, err := os.ReadFile(env.store.Path(entry.ID))
		if err != nil || storage.Digest(data) != entry.Digest || len(entries(t, env.store)) != 1 {
			t.Fatal("取消或拒绝删除后原件或目录发生变化")
		}
	}
}
