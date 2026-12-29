package commands

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

const (
	repairTestName   = "研发e\u0301[red]"
	repairTestBroken = "token: synthetic-original-secret\ncontexts: [\n"
	repairTestToken  = "synthetic-new-secret"
)

func repairCLIFixture(t *testing.T) (commandtest.Sandbox, model.Entry, string) {
	t.Helper()
	env := commandtest.Isolate(t)
	source := filepath.Join(env.Home, "original.yaml")
	clitest.Put(t, source, commandtest.Config("https://original.example.invalid", "synthetic-old"))
	invoke(t, "y\n", "import", "--no-edit", "--name", repairTestName, "--group", "lab", "--tags", "green", source)
	invoke(t, "", "use", repairTestName)
	entry := commandtest.Entries(t, env.Store)[0]
	entry.Probe = model.Probe{Time: time.Unix(20, 0).UTC(), Status: "available", Version: "v1.36.0"}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry}})
	}); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(env.Home, "替换 config.yaml")
	clitest.Put(t, candidate, commandtest.Config("https://replacement.example.invalid:6443", repairTestToken))
	clitest.Put(t, env.Store.Path(entry.ID), repairTestBroken)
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
	managed := env.Store.Path(entry.ID)
	clitest.Put(t, candidate, commandtest.Config("https://replacement.example.invalid:6443/synthetic-path-secret?token=synthetic-query-secret", repairTestToken))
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
			assertRepairTestNoRescue(t, env.Store.RootPath())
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
	if link, err := os.Readlink(filepath.Join(env.Home, ".kube", "config")); err != nil || link != managed || os.Getenv("KUBECONFIG") != managed {
		t.Fatal("repair changed the global link or KUBECONFIG")
	}
	after := commandtest.Entries(t, env.Store)[0]
	if after.Digest == entry.Digest || after.Probe != (model.Probe{}) {
		t.Fatal("repair did not update the digest and clear probe history")
	}
	after.Digest, after.Probe = entry.Digest, entry.Probe
	if !reflect.DeepEqual(after, entry) {
		t.Fatal("repair changed the stable ID, source, context or management info")
	}
}

func TestRepairResultWriteFailureKeepsCommittedRepair(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	out := &failPreviewAt{label: "Repaired entry"}
	var diag bytes.Buffer
	code := Execute([]string{"repair", entry.ID, "--from", candidate}, strings.NewReader("yes\n"), out, &diag)
	if code != 1 || !out.failed {
		t.Fatalf("结果写入失败：code=%d failed=%v", code, out.failed)
	}
	assertRepairRedacted(t, diag.String())
	after := commandtest.Entries(t, env.Store)[0]
	if after.ID != entry.ID || after.Digest == entry.Digest || after.Probe != (model.Probe{}) {
		t.Fatal("输出失败后应保留已提交的修复")
	}
	data, err := os.ReadFile(env.Store.Path(entry.ID))
	if err != nil || !bytes.Contains(data, []byte("replacement.example.invalid")) {
		t.Fatalf("受管文件未保留替换配置：%v", err)
	}
	copies, err := filepath.Glob(filepath.Join(env.Store.Root, "backups", "repair-*.yaml"))
	if err != nil || len(copies) != 1 {
		t.Fatalf("救援副本数=%d err=%v", len(copies), err)
	}
	assertRepairTestFile(t, copies[0], repairTestBroken)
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
			managed, want := env.Store.Path(entry.ID), repairTestBroken
			preview := failure != "candidate context"
			if !preview {
				clitest.Put(t, candidate, strings.ReplaceAll(commandtest.Config("https://replacement.example.invalid", repairTestToken), "shared", "other"))
			}
			input := onRepairInput(func() {
				if !preview || !strings.Contains(diag.String(), "Original rescue path:") {
					t.Fatal("confirmation read before displaying a valid preview")
				}
				assertRepairTestNoRescue(t, env.Store.RootPath())
				switch failure {
				case "changed after preview":
					want = "synthetic concurrent writer\n"
					clitest.Put(t, managed, want)
				case "rescue blocked":
					clitest.Put(t, filepath.Join(env.Store.RootPath(), "backups"), "not a directory")
				}
			})
			code := Execute([]string{"repair", entry.ID, "--from", candidate}, input, &out, &diag)
			if code != 1 || out.Len() != 0 || strings.Contains(diag.String(), "[y/N]") != preview {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &diag)
			}
			assertRepairRedacted(t, diag.String())
			assertRepairTestFile(t, managed, want)
			assertRepairTestNoRescue(t, env.Store.RootPath())
			if got := commandtest.Entries(t, env.Store)[0]; !reflect.DeepEqual(got, entry) {
				t.Fatal("failed repair changed the catalog record")
			}
		})
	}
}

func TestRepairCLIDamagedV1DoesNotMigrate(t *testing.T) {
	env, entry, candidate := repairCLIFixture(t)
	root := filepath.Join(env.Home, "damaged-v1-library")
	managed := filepath.Join(root, "configs", entry.ID+".yaml")
	clitest.Put(t, managed, repairTestBroken)
	database := filepath.Join(root, "kswitch.db")
	// 用真实归档使用的 v1 快照生成器准备迁移边界，再放入损坏的受管文件。
	if err := env.Store.WithSnapshot(func(tx storage.SnapshotReader) error { return tx.Snapshot(database, storage.SnapshotLegacy) }); err != nil {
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
	clitest.AllowColor(t)
	preview := importing.RepairPreview{Name: repairTestName, ID: strings.Repeat("abcdef", 15), Context: "原上下文",
		Server: "https://example.invalid:6443", Fault: importing.RepairInvalidReferences,
		BackupPath: "/" + strings.Repeat("研发e\u0301", 20) + "/original.yaml", AffectsShared: true, ClearsProbe: true}
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%d/%d", lang, width), func(t *testing.T) {
				draw := func() string {
					diag := &layoutTTY{width: width}
					a := app{lang: lang, console: console.Console{Lang: lang, Out: diag, In: bufio.NewReader(strings.NewReader(""))},
						repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
							return terminalRepairPlan{preview: preview, commit: func() error { t.Fatal("empty input committed"); return nil }}, nil
						})}
					if err := a.executeCobra([]string{"repair", preview.ID, "--from", "candidate.yaml"}); !errors.Is(err, interaction.ErrCancelled) {
						t.Fatal(err)
					}
					return diag.String()
				}
				styled := draw()
				plain := clitest.Plain(styled)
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
	u := view.New(&buf, locale.English)
	u.Fields(presentation.Indent, interaction.RepairFields(locale.English, preview)...)
	if !strings.Contains(buf.String(), "Namespace: -") || !strings.Contains(buf.String(), preview.BackupPath) {
		t.Error("dumb/non-TTY output did not preserve the placeholder and full path")
	}
}

func TestRepairErrorsAreRedacted(t *testing.T) {
	for _, stage := range []string{"preview", "commit"} {
		t.Run(stage, func(t *testing.T) {
			var diag bytes.Buffer
			secretErr := errors.New("synthetic-error-secret\x1b[31m")
			a := app{console: console.Console{Out: &diag, In: bufio.NewReader(strings.NewReader("y\n"))},
				repairer: repairerFunc(func(context.Context, string, string) (importing.RepairPlan, error) {
					if stage == "preview" {
						return nil, secretErr
					}
					return terminalRepairPlan{commit: func() error { return secretErr }}, nil
				})}
			err := a.executeCobra([]string{"repair", "id", "--from", "source"})
			if !errors.Is(err, secretErr) || !strings.Contains(err.Error(), "cannot "+stage+" repair") {
				t.Fatal("repair failure did not preserve the cause and safe stage")
			}
			assertRepairRedacted(t, diag.String()+err.Error()+locale.SimplifiedChinese.Localize(err).Error())
		})
	}
}
