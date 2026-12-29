package integration_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

type failPreviewAt struct {
	label  string
	failed bool
	short  bool
}

func (w *failPreviewAt) Write(p []byte) (int, error) {
	if !w.failed && bytes.Contains(p, []byte(w.label)) {
		w.failed = true
		if w.short {
			return len(p) - 1, nil
		}
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestRepairRequiresCompletePreview(t *testing.T) {
	for _, label := range []string{"Original rescue path", interaction.RepairQuestion} {
		t.Run(label, func(t *testing.T) {
			env, entry, candidate := repairCLIFixture(t)
			w := &failPreviewAt{label: label}
			input := strings.NewReader("y\n")
			code := commands.Execute([]string{"repair", entry.ID, "--from", candidate}, input, io.Discard, w)
			if !w.failed || code != 1 || input.Len() != 2 {
				t.Fatalf("failed=%v exit=%d unread=%d", w.failed, code, input.Len())
			}
			assertRepairTestFile(t, env.Store.Path(entry.ID), repairTestBroken)
			assertRepairTestNoRescue(t, env.Store.Root)
		})
	}
}

func TestWriteRequiresCompletePreview(t *testing.T) {
	for _, tc := range []struct {
		command, label string
		short          bool
	}{
		{"rm", "API Server", false}, {"edit", "Changed", false}, {"restore", "Target library", false},
		{"rm", "API Server", true},
	} {
		name := tc.command
		if tc.short {
			name += "/short-write"
		}
		t.Run(name, func(t *testing.T) {
			env := commandtest.Isolate(t)
			path := filepath.Join(env.Home, "demo")
			clitest.Put(t, path, commandtest.Config("https://demo.example.invalid", "test-token"))
			invoke(t, "y\n", "import", "--no-edit", path)
			entry := commandtest.Entries(t, env.Store)[0]
			args := []string{tc.command, entry.ID}
			target := filepath.Join(env.Home, "restored")
			var form string
			switch tc.command {
			case "restore":
				bundle := filepath.Join(env.Home, "snapshot.tar.gz")
				invoke(t, "", "backup", bundle)
				args = []string{"restore", "--to", target, bundle}
			case "edit":
				form = "Changed\n\n\n\n"
			}
			// 表单与确认分开读取，避免缓冲区预读确认字符。
			answer := strings.NewReader("y\n")
			w := &failPreviewAt{label: tc.label, short: tc.short}
			code := commands.Execute(args, io.MultiReader(strings.NewReader(form), answer), io.Discard, w)
			if !w.failed || code != 1 || answer.Len() != 2 {
				t.Errorf("failed=%v exit=%d unread=%d", w.failed, code, answer.Len())
			}
			if got := commandtest.Entries(t, env.Store); len(got) != 1 || got[0].Name != entry.Name || got[0].Digest != entry.Digest {
				t.Error("预览失败仍修改了目录")
			}
			if data, err := os.ReadFile(env.Store.Path(entry.ID)); err != nil || storage.Digest(data) != entry.Digest {
				t.Error("预览失败后原件丢失或被改写")
			}
			if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
				t.Error("预览失败仍发布了恢复目标")
			}
		})
	}
}
