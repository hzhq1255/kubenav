package integration_test

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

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
