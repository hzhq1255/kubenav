package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestTUIRepairSelectedDamagedEntry(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	t.Setenv("NO_COLOR", "")
	d, quit := startTestUI(t, testApp(env, locale.SimplifiedChinese))
	d.expect("配置无效", "F 修复")
	d.typeText("F")
	d.expect("修复 · 本地 kubeconfig")
	d.press(tcell.KeyEnter)
	d.expect("已取消。")
	assertRepairTestNoRescue(t, env.store.RootPath())

	open := func(path string) {
		d.typeText("F")
		d.expect("修复 · 本地 kubeconfig")
		d.typeText(path)
		d.press(tcell.KeyEnter)
	}
	open(candidate + ".missing")
	d.expect("无法预览修复")
	d.forbid("已修复条目")
	d.press(tcell.KeyEscape)

	open(candidate)
	for _, width := range []int{60, 80, 120} {
		d.resize(width, 32)
		d.expect("修复预览", "> 取消", "替换损坏的配置？", "救援副本含未加密凭据", "原件救援路径")
		d.forbid("synthetic-original-secret", repairTestToken, "apiVersion:")
		if _, colored := d.snapshot(); colored {
			t.Error("NO_COLOR repair view emitted custom colors")
		}
	}
	d.press(tcell.KeyEnd)
	d.expect("将清空此条目的探测历史。", "KUBECONFIG 不变。")
	d.press(tcell.KeyEnter)
	d.expect("已取消。")
	assertRepairTestFile(t, env.store.Path(entry.ID), repairTestBroken)
	assertRepairTestNoRescue(t, env.store.RootPath())

	open(candidate)
	d.expect("> 取消")
	d.resize(30, 10)
	d.expect("请放大终端")
	d.typeText("y")
	d.resize(60, 32)
	d.expect("修复预览", "> 取消")
	d.press(tcell.KeyDown)
	d.expect("> 修复")
	d.press(tcell.KeyEnter)
	d.expect("已修复条目", "未探测")
	d.forbid("F 修复", "配置无效")
	quit()

	matches, err := filepath.Glob(filepath.Join(env.store.RootPath(), "backups", "repair-"+entry.ID+"-*.yaml"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected one rescue copy for selected ID: %v", err)
	}
	assertRepairTestFile(t, matches[0], repairTestBroken)
}

func TestTUIRepairPreservesTrailingSpaceInCandidatePath(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	const chosenToken = "synthetic-trailing-space-secret"
	chosen := candidate + " "
	put(t, chosen, config("https://replacement.example.invalid:6443", chosenToken))
	managed := env.store.Path(entry.ID)
	d, quit := startTestUI(t, testApp(env, locale.English))
	d.expect("F Repair")
	submitPath := func(path string) {
		d.typeText("F")
		d.expect("Repair · local kubeconfig")
		d.typeText(path)
		d.press(tcell.KeyEnter)
	}
	submitPath(" \u3000 ")
	d.expect("Cancelled.")
	assertRepairTestFile(t, managed, repairTestBroken)
	assertRepairTestNoRescue(t, env.store.RootPath())

	submitPath(chosen)
	d.expect("Repair preview", "> Cancel", "https://replacement.example.invalid:6443", "Namespace: team")
	d.forbid(repairTestToken, chosenToken, "synthetic-original-secret", "apiVersion:")
	d.press(tcell.KeyDown, tcell.KeyEnter)
	d.expect("Repaired entry")
	d.forbid(repairTestToken, chosenToken, "synthetic-original-secret", "apiVersion:")
	quit()

	data, err := os.ReadFile(managed)
	if err != nil {
		t.Fatal(err)
	}
	parsed, details, err := kube.ParseManaged(data, entry.Context)
	if err != nil {
		t.Fatal("repaired file is not a valid managed kubeconfig")
	}
	if parsed.AuthInfos[details.User].Token != chosenToken {
		t.Fatal("managed file did not use the credentials from the filename with a trailing space")
	}
}

func TestTUIRepairRedactsAPIPathAfterConfirmation(t *testing.T) {
	const origin, secretPath = "https://r.invalid:6443", "/p9x"
	const server = origin + secretPath
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			env, entry, candidate := repairCLIFixture(t)
			source := config(server, repairTestToken)
			put(t, candidate, source)
			d, quit := startTestUI(t, testApp(env, locale.English))
			d.resize(width, 32)
			d.expect("F Repair")
			d.typeText("F")
			d.expect("Repair · local kubeconfig")
			d.typeText(candidate)
			d.press(tcell.KeyEnter)
			d.expect("Repair preview", "> Cancel", origin)
			d.press(tcell.KeyDown, tcell.KeyEnter)
			d.expect("Repaired entry", "Selected context", origin)
			screen, _ := d.snapshot()
			if strings.Contains(screen, secretPath) {
				t.Fatal("the first catalog screen after repair exposed the API path")
			}
			wantOrigins := 1 // 中窄屏由选中项摘要显示地址，宽屏目录行也显示。
			if width == 120 {
				wantOrigins = 2
			}
			if strings.Count(screen, origin) != wantOrigins {
				t.Fatal("catalog or selected-entry summary did not show the complete safe origin")
			}

			d.press(tcell.KeyEnter)
			d.expect("Context details", "API Server: "+origin)
			screen, _ = d.snapshot()
			if strings.Contains(screen, secretPath) {
				t.Fatal("entry details exposed the API path")
			}
			d.press(tcell.KeyEscape)
			quit()

			assertRepairTestFile(t, candidate, source)
			data, err := os.ReadFile(env.store.Path(entry.ID))
			if err != nil {
				t.Fatal(err)
			}
			parsed, details, err := kube.ParseManaged(data, entry.Context)
			if err != nil || parsed.Clusters[details.Cluster].Server != server {
				t.Fatal("repair changed the API URL stored in the managed file")
			}
			var machine struct {
				Server string `json:"server"`
			}
			output := invoke(t, "", "show", entry.ID, "-o", "json")
			if err := json.Unmarshal([]byte(output), &machine); err != nil || machine.Server != server {
				t.Fatal("structured show no longer preserves the original API URL")
			}
		})
	}
}
