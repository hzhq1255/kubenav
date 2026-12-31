package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
)

func TestTUIImportAndSourceRefreshWaitForConfirmation(t *testing.T) {
	env := isolate(t)
	t.Setenv("NO_COLOR", "")
	t.Chdir(env.home)
	source := filepath.Join(env.home, "source.yaml")
	put(t, source, config("https://before.example.invalid", "test-before"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Existing entry", source)
	original := entries(t, env.store)[0]
	invoke(t, "", "use", original.ID)
	candidate := filepath.Join(env.home, "candidate.yaml")
	put(t, candidate, config("https://other.example.invalid", "test-other"))

	d, quit := startTestUI(t, testApp(env, i18n.English))
	d.expect("Existing entry")
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyEnter)
	d.expect("Local kubeconfig path")
	d.typeText(filepath.Base(candidate))
	d.press(tcell.KeyEnter)
	d.expect("Management info", "candidate")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Import preview", "add: candidate", "Cancel")
	d.press(tcell.KeyEnter)
	d.expect("Cancelled.")
	if got := entries(t, env.store); len(got) != 1 || got[0].ID != original.ID {
		t.Fatalf("import cancellation did not preserve the original catalog")
	}

	put(t, source, config("https://after.example.invalid", "test-after"))
	d.typeText("R")
	d.expect("Refresh preview", "refresh: Existing entry", "https://before.example.invalid", "https://after.example.invalid",
		"Global default · API changed", "> Cancel", "Refresh from source")
	d.forbid("test-before", "test-after")
	d.resize(60, 12)
	d.expect("API changed", "Global default", "https://before.example.invalid", "https://after.example.invalid", "> Cancel")
	d.resize(36, 12)
	d.expect("Global default · API changed", "> Cancel", "Refresh from source", "PgUp/PgDn")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("> Cancel", "Review API", "New: https://after", "alid")
	if entries(t, env.store)[0].Digest != original.Digest {
		t.Fatal("地址未显示完整就写入刷新")
	}
	d.press(tcell.KeyHome)
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("Refresh preview", "refresh: Existing entry", "> Cancel", "Refresh from source")
	}
	if _, colored := d.snapshot(); colored {
		t.Fatal("NO_COLOR 下的刷新确认仍使用自定义颜色")
	}
	d.press(tcell.KeyEnd)
	d.expect("Existing shell and run copies stay unchanged.", "Refreshing clears the previous probe result.", "> Cancel")
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	if got := entries(t, env.store)[0]; got.Digest != original.Digest {
		t.Fatal("refresh changed the configuration before confirmation")
	}
	d.typeText("R")
	d.expect("Refresh preview", "> Cancel")
	d.press(tcell.KeyEnter)
	d.expect("Cancelled.")
	if got := entries(t, env.store)[0]; got.Digest != original.Digest {
		t.Fatal("默认取消仍修改了受管配置")
	}
	d.typeText("R")
	d.expect("Refresh preview", "refresh: Existing entry", "Write the previewed changes")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Saved 1 entries")
	quit()
	if got := entries(t, env.store); len(got) != 1 || got[0].ID != original.ID ||
		got[0].Digest == original.Digest || got[0].Name != original.Name {
		t.Fatal("confirmed refresh did not replace only the selected entry's configuration")
	}
}

func TestTUILegacyPartialImport(t *testing.T) {
	env := isolate(t)
	legacy := filepath.Join(env.home, ".kube", "config-")
	put(t, legacy+"valid", config("https://legacy.invalid", "synthetic"))
	put(t, legacy+"invalid", "bad: [")
	d, quit := startTestUI(t, testApp(env, i18n.English))
	d.expect("KubeNav")
	d.typeText("a")
	d.expect("Import source")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Management info", "valid")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Import preview", "1 to write; 1 will not be written.")
	d.typeText("y")
	d.expect("Saved 1 entries; 1 not written.")
	d.press(tcell.KeyEscape)
	d.expect("1/1 contexts")
	d.typeText("e")
	d.expect("Management info")
	d.press(tcell.KeyEscape)
	d.expect("Cancelled.")
	d.typeText("e")
	d.expect("Management info")
	d.press(tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	d.expect("Edit preview", "None")
	d.typeText("n")
	d.expect("Cancelled.")
	if err := os.Remove(legacy + "valid"); err != nil {
		t.Fatal(err)
	}
	d.typeText("R")
	d.expect("No changes to write.")
	d.press(tcell.KeyEscape)
	quit()
	if got := entries(t, env.store); len(got) != 1 || got[0].Name != "valid" {
		t.Fatal("failed refresh changed library")
	}
}
