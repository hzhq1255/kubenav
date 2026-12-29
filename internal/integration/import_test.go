package integration_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/internal/wiring"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestCLIRefreshPreviewLocalNamespace(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("TMPDIR", env.Home)
	t.Setenv("NO_COLOR", "")
	source := filepath.Join(env.Home, "配置 e\u0301.yaml")
	const server, token, query = "https://same.invalid:6443", "fixture-token", "fixture-query"
	clitest.Put(t, source, strings.Replace(commandtest.Config(server+"?auth="+query, token), ", namespace: team", "", 1))
	invoke(t, "y\n", "import", "--no-edit", "--group", "team", "--tags", "blue", source)
	initial := commandtest.Entries(t, env.Store)[0]
	invoke(t, "", "use", initial.ID)
	invoke(t, "", "ns", "local-only")
	before := commandtest.Entries(t, env.Store)[0]
	before.Probe = model.Probe{Status: kube.Available, Version: "v1.35.0"}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: before}})
	}); err != nil {
		t.Fatal(err)
	}
	a := wiring.Bind(env.Home, env.Store)
	copy, err := a.Runtime.Open("session", activation.SwitchTarget{ID: before.ID}, "local-only")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Runtime.Close(copy); err != nil {
			t.Error(err)
		}
	})
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	managedPath := env.Store.Path(before.ID)
	prior, copied := read(managedPath), read(copy.Path)
	args := []string{"import", "--refresh", "--no-edit", source}
	for _, answer := range []string{"\n", "y\n"} {
		var out, stderr bytes.Buffer
		wantCode := 2
		if answer == "y\n" {
			wantCode = 0
		}
		if code := commands.Execute(args, strings.NewReader(answer), &out, &stderr); code != wantCode || out.Len() != 0 {
			t.Fatalf("刷新退出码 %d，预期 %d，stdout 字节数 %d", code, wantCode, out.Len())
		}
		text := stderr.String()
		for _, forbidden := range []string{"\x1b", token, query} {
			if strings.Contains(text, forbidden) {
				t.Fatal("非 TTY 预览包含样式或凭据")
			}
		}
		for _, want := range []string{"Refresh preview", before.ID, source, "API Server before: " + server,
			"API Server after: " + server, "Namespace before: local-only", "Namespace after: default (implicit)",
			"Global default: References this file", "Terminals that directly reference this file will use the updated configuration.",
			"Existing shell and run copies stay unchanged.", "Refreshing clears the previous probe result.", "[y/N]"} {
			if !strings.Contains(clitest.WithoutWhitespace(text), clitest.WithoutWhitespace(want)) {
				t.Errorf("刷新预览缺少 %q", want)
			}
		}
		after := commandtest.Entries(t, env.Store)[0]
		data := read(managedPath)
		if after.ID != before.ID || !after.SameMetadata(before) || after.Source != before.Source ||
			a.Runtime.DefaultID() != before.ID || !bytes.Equal(copied, read(copy.Path)) {
			t.Fatal("条目身份、管理信息、默认引用或独立会话副本发生变化")
		}
		if wantCode == 2 {
			if after.Probe != before.Probe || after.Digest != before.Digest || !bytes.Equal(prior, data) {
				t.Fatal("空回车取消仍修改了文件、摘要或探测历史")
			}
		} else {
			details, err := kube.InspectManaged(data, after.Context)
			if err != nil || !details.NamespaceImplicit || after.Digest != initial.Digest || after.Probe != (model.Probe{}) {
				t.Fatal("确认后未恢复为来源的隐式命名空间，或未清除探测历史")
			}
		}
	}
}

func TestImportFocusWithHiddenAPIPath(t *testing.T) {
	env := commandtest.Isolate(t)
	path := filepath.Join(env.Home, "focus.yaml")
	const origin = "https://same.invalid"
	clitest.Put(t, path, commandtest.Config(origin+"/private", "test"))
	a := wiring.Bind(env.Home, env.Store)
	source := importing.ImportSource{Kind: importing.LocalFile, Locator: env.Home + "/./focus.yaml"}
	draft, problems, err := interaction.CollectImport(t.Context(), a.Importer, source, model.Metadata{}, interaction.ImportSelection{All: true})
	if err != nil || len(problems) != 0 {
		t.Fatalf("导入来源读取失败: %v，问题数 %d", err, len(problems))
	}
	plan, _, err := a.Importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if items := plan.Items(); len(items) != 1 || items[0].Server != origin {
		t.Fatal("预览应隐藏 API 路径")
	}
	result, err := plan.Commit()
	if err != nil || len(result.IDs) != 1 || result.IDs[0] != commandtest.Entries(t, env.Store)[0].ID {
		t.Fatal("隐藏 API 路径后未能定位新增条目")
	}
}

func TestRefreshRequiresCompletePreview(t *testing.T) {
	env := commandtest.Isolate(t)
	path := filepath.Join(env.Home, "refresh.yaml")
	const origin = "https://same.invalid"
	clitest.Put(t, path, commandtest.Config(origin+"/sensitive-before", "test"))
	invoke(t, "y\n", "import", "--no-edit", path)
	before := commandtest.Entries(t, env.Store)[0]
	clitest.Put(t, path, commandtest.Config(origin+"/sensitive-after", "test"))
	args := []string{"import", "--refresh", "--no-edit", path}
	var out, diag bytes.Buffer
	if code := commands.Execute(args, strings.NewReader("n\n"), &out, &diag); code != 2 ||
		strings.Contains(diag.String(), "sensitive-") || !strings.Contains(diag.String(), "The API Server path will change.") {
		t.Fatal("仅 API 路径变化时应提示变化而不显示原文")
	}
	for _, label := range []string{"API Server after", "Write the previewed changes?"} {
		w := &failPreviewAt{label: label}
		input := strings.NewReader("y\n")
		code := commands.Execute(args, input, &out, w)
		data, err := os.ReadFile(env.Store.Path(before.ID))
		if !w.failed || code != 1 || input.Len() != 2 || err != nil || storage.Digest(data) != before.Digest ||
			commandtest.Entries(t, env.Store)[0].Digest != before.Digest {
			t.Fatalf("%s: failed=%v exit=%d unread=%d err=%v", label, w.failed, code, input.Len(), err)
		}
	}
}

func TestCLIImportPathNonTTY(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Chdir(env.Home)
	t.Setenv("NO_COLOR", "")
	clitest.Put(t, "团队 dir/本地 文件.yaml", commandtest.Config("https://local.invalid", "synthetic"))
	for _, term := range []string{"xterm-256color", "dumb"} {
		t.Setenv("TERM", term)
		var out, stderr bytes.Buffer
		args := []string{"import", "--no-edit", "--all-contexts"}
		if code := commands.Execute(args, strings.NewReader("1\n团队 dir/本\t\n"), &out, &stderr); code != 1 {
			t.Fatalf("typed Tab triggered completion: code=%d stderr=%s", code, &stderr)
		}
		if code := commands.Execute(args, strings.NewReader("1\n团队 dir/本地 文件.yaml\nn\n"), &out, &stderr); code != 2 {
			t.Fatalf("cancel: code=%d stderr=%s", code, &stderr)
		}
		if _, err := os.Stat(env.Root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancel created a library: %v", err)
		}
		if out.Len() != 0 || strings.Contains(stderr.String(), "Tab") || strings.Contains(stderr.String(), "\x1b") {
			t.Fatalf("non-TTY streams changed: stdout=%q stderr=%q", &out, &stderr)
		}
	}
	var out, stderr bytes.Buffer
	args := []string{"import", "--no-edit", "--all-contexts"}
	if code := commands.Execute(args, strings.NewReader("1\n团队 dir/本地 文件.yaml\ny\n"), &out, &stderr); code != 0 || len(commandtest.Entries(t, env.Store)) != 1 {
		t.Fatalf("line input did not import: code=%d stderr=%s", code, &stderr)
	}
}
