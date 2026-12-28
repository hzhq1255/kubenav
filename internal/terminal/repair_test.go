package terminal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const (
	repairTestName   = "研发e\u0301[red]"
	repairTestBroken = "token: synthetic-original-secret\ncontexts: [\n"
	repairTestToken  = "synthetic-new-secret"
)

func repairCLIFixture(t *testing.T) (sandbox, model.Entry, string) {
	t.Helper()
	env := isolate(t)
	source := filepath.Join(env.home, "original.yaml")
	put(t, source, config("https://original.example.invalid", "synthetic-old"))
	invoke(t, "y\n", "import", "--no-edit", "--name", repairTestName, "--group", "lab", "--tags", "green", source)
	invoke(t, "", "use", repairTestName)
	entry := entries(t, env.store)[0]
	entry.Probe = model.Probe{Time: time.Unix(20, 0).UTC(), Status: "available", Version: "v1.36.0"}
	if err := env.store.With(func(tx *storage.Session) error {
		return tx.Apply([]storage.Change{{Entry: entry}})
	}); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(env.home, "替换 config.yaml")
	put(t, candidate, config("https://replacement.example.invalid:6443", repairTestToken))
	put(t, env.store.Path(entry.ID), repairTestBroken)
	return env, entry, candidate
}

func assertRepairTestFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("unexpected file contents: %v", err)
	}
}

func assertRepairTestNoRescue(t *testing.T, root string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, "backups", "repair-*.yaml"))
	if err != nil || len(matches) > 0 {
		t.Fatalf("repair created a rescue copy before confirmation: %v", err)
	}
}

func TestRepairCLIRequiresExactIDAndConfirmation(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	for _, args := range [][]string{{"repair", "--help"}, {"--help"}} {
		help := invoke(t, "", args...)
		if !strings.Contains(help, "kubenav repair ID --from FILE") || !strings.Contains(help, "--from") ||
			!strings.Contains(help, "by full ID") {
			t.Fatalf("repair help does not describe the accepted syntax: %s", help)
		}
	}
	managed := env.store.Path(entry.ID)
	put(t, candidate, config("https://replacement.example.invalid:6443/synthetic-path-secret?token=synthetic-query-secret", repairTestToken))
	t.Setenv("KUBECONFIG", managed)
	args := []string{"repair", entry.ID, "--from", candidate}
	for _, tc := range []struct {
		name, input string
		args        []string
		code        int
		preview     bool
	}{
		{"EOF", "", args, 2, true},
		{"empty", "\n", args, 2, true},
		{"no", "n\n", args, 2, true},
		{"exact name", "y\n", []string{"repair", entry.Name, "--from", candidate}, 1, false},
		{"prefix", "y\n", []string{"repair", entry.ID[:8], "--from", candidate}, 1, false},
		{"no source", "y\n", []string{"repair", entry.ID}, 1, false},
		{"blank source", "y\n", []string{"repair", entry.ID, "--from="}, 1, false},
		{"missing candidate", "y\n", []string{"repair", entry.ID, "--from", candidate + ".missing"}, 1, false},
		{"extra arguments", "y\n", append(append([]string{}, args...), "extra"), 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			if got := Execute(tc.args, strings.NewReader(tc.input), &out, &diag); got != tc.code || out.Len() != 0 ||
				strings.Contains(diag.String(), "Repair preview") != tc.preview || strings.Contains(diag.String(), "\x1b") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", got, &out, &diag)
			}
			assertRepairTestFile(t, managed, repairTestBroken)
			assertRepairTestNoRescue(t, env.store.RootPath())
		})
	}
	var out, diag bytes.Buffer
	if got := Execute(args, strings.NewReader("yes\n"), &out, &diag); got != 0 || out.String() != "Repaired entry: "+entry.Name+"\n" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", got, &out, &diag)
	}
	for _, want := range []string{entry.Name, entry.ID, "Context: shared", "Invalid kubeconfig", "https://replacement.example.invalid:6443",
		"Namespace: team", "shared file will see the replacement", "Probe history", "unencrypted credentials", "not a library backup", "[y/N]"} {
		if !strings.Contains(withoutWhitespace(diag.String()), withoutWhitespace(want)) {
			t.Errorf("preview missing %q: %s", want, &diag)
		}
	}
	assertRepairRedacted(t, diag.String()+out.String())
	match := regexp.MustCompile(`(?m)^  Original rescue path:[ \n]+(/[^\n]+\.yaml)$`).FindStringSubmatch(diag.String())
	if len(match) != 2 {
		t.Fatalf("full rescue path missing: %s", &diag)
	}
	assertRepairTestFile(t, match[1], repairTestBroken)
	if link, err := os.Readlink(filepath.Join(env.home, ".kube", "config")); err != nil || link != managed || os.Getenv("KUBECONFIG") != managed {
		t.Fatal("repair changed the global link or KUBECONFIG")
	}
	after := entries(t, env.store)[0]
	if after.Digest == entry.Digest || after.Probe != (model.Probe{}) {
		t.Fatal("repair did not update the digest and clear probe history")
	}
	after.Digest, after.Probe = entry.Digest, entry.Probe
	if !reflect.DeepEqual(after, entry) {
		t.Fatal("repair changed the stable ID, source, context or management info")
	}
}

func assertRepairRedacted(t *testing.T, output string) {
	t.Helper()
	for _, secret := range []string{"synthetic-original-secret", repairTestToken, "synthetic-path-secret",
		"synthetic-query-secret", "synthetic-error-secret", "apiVersion:", "contexts:", "\x1b[31m"} {
		if strings.Contains(output, secret) {
			t.Fatal("repair exposed synthetic credentials, YAML or terminal control characters")
		}
	}
}

type onRepairInput func()

func (f onRepairInput) Read(p []byte) (int, error) {
	f()
	return copy(p, "y\n"), nil
}

func TestRepairCLIFailureDoesNotOverwrite(t *testing.T) {
	for _, failure := range []string{"candidate context", "changed after preview", "rescue blocked"} {
		t.Run(failure, func(t *testing.T) {
			env, entry, candidate := repairCLIFixture(t)
			var out, diag bytes.Buffer
			managed, want := env.store.Path(entry.ID), repairTestBroken
			preview := failure != "candidate context"
			if !preview {
				put(t, candidate, strings.ReplaceAll(config("https://replacement.example.invalid", repairTestToken), "shared", "other"))
			}
			input := onRepairInput(func() {
				if !preview || !strings.Contains(diag.String(), "Original rescue path:") {
					t.Fatal("confirmation read before displaying a valid preview")
				}
				assertRepairTestNoRescue(t, env.store.RootPath())
				switch failure {
				case "changed after preview":
					want = "synthetic concurrent writer\n"
					put(t, managed, want)
				case "rescue blocked":
					put(t, filepath.Join(env.store.RootPath(), "backups"), "not a directory")
				}
			})
			code := Execute([]string{"repair", entry.ID, "--from", candidate}, input, &out, &diag)
			if code != 1 || out.Len() != 0 || strings.Contains(diag.String(), "[y/N]") != preview {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &diag)
			}
			assertRepairRedacted(t, diag.String())
			assertRepairTestFile(t, managed, want)
			assertRepairTestNoRescue(t, env.store.RootPath())
			if got := entries(t, env.store)[0]; !reflect.DeepEqual(got, entry) {
				t.Fatal("failed repair changed the catalog record")
			}
		})
	}
}

func TestRepairCLIDamagedV1DoesNotMigrate(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	root := filepath.Join(env.home, "damaged-v1-library")
	managed := filepath.Join(root, "configs", entry.ID+".yaml")
	put(t, managed, repairTestBroken)
	database := filepath.Join(root, "kswitch.db")
	// 用真实归档使用的 v1 快照生成器准备迁移边界，再放入损坏的受管文件。
	if err := env.store.With(func(tx *storage.Session) error { return tx.Snapshot(database, storage.SnapshotLegacy) }); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBENAV_HOME", root)
	for _, tc := range []struct {
		input string
		code  int
	}{{"\n", 2}, {"y\n", 0}} {
		var out, diag bytes.Buffer
		code := Execute([]string{"repair", entry.ID, "--from", candidate}, strings.NewReader(tc.input), &out, &diag)
		if code != tc.code || !strings.Contains(diag.String(), "Repair preview") {
			t.Fatalf("exit=%d, want %d: %s", code, tc.code, &diag)
		}
		if _, err := storage.ReadSnapshot(database, storage.SnapshotLegacy); err != nil {
			t.Fatalf("repair must leave the active database at v1: %v", err)
		}
		if tc.code == 2 {
			assertRepairTestFile(t, managed, repairTestBroken)
			assertRepairTestNoRescue(t, root)
		}
	}
	invoke(t, "", "ls")
	if matches, err := filepath.Glob(filepath.Join(root, "backups", "pre-migration-v1-*.tgz")); err != nil || len(matches) != 1 {
		t.Fatalf("next normal open did not make a verified migration backup: %v", err)
	}
}

type repairerFunc func(context.Context, string, string) (importing.RepairPlan, error)

func (f repairerFunc) PlanRepair(ctx context.Context, id, path string) (importing.RepairPlan, error) {
	return f(ctx, id, path)
}

type terminalRepairPlan struct {
	preview importing.RepairPreview
	commit  func() error
}

func (p terminalRepairPlan) Preview() importing.RepairPreview { return p.preview }

func (p terminalRepairPlan) Commit() error { return p.commit() }

func TestRepairPreviewTerminalWidths(t *testing.T) {
	allowTerminalColor(t)
	preview := importing.RepairPreview{Name: repairTestName, ID: strings.Repeat("abcdef", 15), Context: "原上下文",
		Server: "https://example.invalid:6443", Fault: importing.RepairInvalidReferences,
		BackupPath: "/" + strings.Repeat("研发e\u0301", 20) + "/original.yaml", AffectsShared: true, ClearsProbe: true}
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				draw := func() string {
					diag := &layoutTTY{width: width}
					a := app{lang: lang, console: console{lang: lang, out: diag, in: bufio.NewReader(strings.NewReader(""))},
						repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
							return terminalRepairPlan{preview: preview, commit: func() error { t.Fatal("empty input committed"); return nil }}, nil
						})}
					if err := a.repair(preview.ID, "candidate.yaml"); !errors.Is(err, interaction.ErrCancelled) {
						t.Fatal(err)
					}
					return diag.String()
				}
				styled := draw()
				plain := stripUIStyle(styled)
				if styled == plain {
					t.Fatal("expected existing semantic styles")
				}
				for _, line := range strings.Split(plain, "\n") {
					if render.Width(line) > width {
						t.Errorf("line exceeds %d columns: %q", width, line)
					}
				}
				for _, want := range []string{preview.Name, preview.ID, preview.BackupPath, preview.Context, lang.Text("Invalid kubeconfig references"),
					lang.Text("Namespace") + lang.Text(":") + "—", lang.Text(interaction.RepairRescueWarning)} {
					if !strings.Contains(withoutWhitespace(plain), withoutWhitespace(want)) {
						t.Errorf("preview lost %q:\n%s", want, plain)
					}
				}
				t.Setenv("NO_COLOR", "")
				if got := draw(); got != plain {
					t.Fatalf("NO_COLOR changed preview text:\n%s", got)
				}
			})
		}
	}
	t.Setenv("TERM", "dumb")
	var buf bytes.Buffer
	u := newCLIUI(&buf, locale.English)
	u.fields(presentation.Indent, interaction.RepairFields(locale.English, preview)...)
	if !strings.Contains(buf.String(), "Namespace: -") || !strings.Contains(buf.String(), preview.BackupPath) {
		t.Error("dumb/non-TTY output did not preserve the placeholder and full path")
	}
}

func TestRepairErrorsAreRedacted(t *testing.T) {
	for _, stage := range []string{"preview", "commit"} {
		t.Run(stage, func(t *testing.T) {
			var diag bytes.Buffer
			secretErr := errors.New("synthetic-error-secret\x1b[31m")
			a := app{console: console{out: &diag, in: bufio.NewReader(strings.NewReader("y\n"))},
				repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
					if stage == "preview" {
						return nil, secretErr
					}
					return terminalRepairPlan{commit: func() error { return secretErr }}, nil
				})}
			err := a.repair("id", "source")
			if !errors.Is(err, secretErr) || !strings.Contains(err.Error(), "cannot "+stage+" repair") {
				t.Fatal("repair failure did not preserve the cause and safe stage")
			}
			assertRepairRedacted(t, diag.String()+err.Error()+locale.SimplifiedChinese.Localize(err).Error())
		})
	}
}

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
			var machine catalogMachineEntry
			output := invoke(t, "", "show", entry.ID, "-o", "json")
			if err := json.Unmarshal([]byte(output), &machine); err != nil || machine.Server != server {
				t.Fatal("structured show no longer preserves the original API URL")
			}
		})
	}
}
