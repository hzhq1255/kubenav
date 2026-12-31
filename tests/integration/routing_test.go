package integration_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestCLIEmptyListAndFlowRouting(t *testing.T) {
	env := commandtest.Isolate(t)
	clitest.AllowColor(t)
	const pathName = "source.yaml"
	var out, stderr bytes.Buffer
	if code := commands.Execute([]string{"ls"}, strings.NewReader(""), &out, &stderr); code != 0 ||
		!strings.Contains(out.String(), "library is empty") || !strings.Contains(out.String(), "kubenav import") || stderr.Len() != 0 {
		t.Fatalf("空库：code=%d out=%q stderr=%q", code, &out, &stderr)
	}
	path := filepath.Join(env.Home, pathName)
	clitest.Put(t, path, commandtest.Config("https://example.invalid", "fixture-secret"))
	entry := func() model.Entry { return commandtest.Entries(t, env.Store)[0] }
	confirmOut := &clitest.Screen{Width: 60}
	out.Reset()
	if code := commands.Execute([]string{"import", "--no-edit", path}, strings.NewReader(""), &out, confirmOut); code != 2 ||
		out.Len() != 0 || !strings.Contains(confirmOut.String(), "\x1b[1m") ||
		!strings.Contains(confirmOut.String(), "y Write  ·  Enter Cancel") || !strings.Contains(confirmOut.String(), "cancelled") ||
		strings.Contains(confirmOut.String(), "fixture-secret") || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatalf("确认须分流，EOF 取消且无写入：%d %q %q", code, &out, confirmOut)
	}
	invoke(t, "y", "import", "--no-edit", path)
	if got := invoke(t, "", "ls", "missing"); !strings.Contains(got, "No matching contexts") ||
		strings.Contains(got, "library is empty") || strings.Contains(got, "AVAILABILITY") {
		t.Fatalf("零匹配不是空库，也不应留表头：%q", got)
	}
	t.Setenv("TERM", "dumb")
	flat := &clitest.Screen{Width: 60}
	if code := commands.Execute([]string{"ls"}, strings.NewReader(""), flat, &stderr); code != 0 ||
		strings.ContainsAny(flat.String(), "\x1b─…") || !strings.Contains(flat.String(), "-----") {
		t.Fatalf("TERM=dumb 无终端控制，仅使用 ASCII 装饰：%d %q", code, flat)
	}
	t.Setenv("TERM", "xterm-256color")
	out.Reset()
	stderr.Reset()
	if code := commands.Execute([]string{"edit", entry().ID}, strings.NewReader("\n\n\n\ny\n"), &out, &stderr); code != 0 ||
		!strings.Contains(out.String(), "No changes to management info.") || strings.Contains(out.String(), "saved") ||
		!strings.Contains(stderr.String(), "Edit preview") || strings.Contains(stderr.String(), "\x1b") || entry().Name != "source" {
		t.Fatalf("无改动的编辑反馈：%d %q %q", code, &out, &stderr)
	}
}
