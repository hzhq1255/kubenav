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
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

// 只中断一次，后续成功写入可暴露错误后的重试、追加和继续提问。
type interruptedStream struct {
	data      bytes.Buffer
	at, calls int
	kind      string
}

func (w *interruptedStream) Write(p []byte) (int, error) {
	w.calls++
	if w.calls != w.at {
		return w.data.Write(p)
	}
	if w.kind == "error" {
		return 0, errors.New("write failed")
	}
	n, _ := w.data.Write(p[:len(p)/2])
	if w.kind == "partial" {
		return n, errors.New("write failed")
	}
	return n, nil
}

func loopbackOutputFixture(t *testing.T) commandtest.Sandbox {
	t.Helper()
	env, entry, contents := switchFixture(t, "f")
	contents = bytes.ReplaceAll(contents, []byte("a.example.invalid"), []byte("127.0.0.1:1"))
	if err := os.WriteFile(env.Store.Path(entry.ID), contents, 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, "", "use", "alpha")
	if got := commandtest.Entries(t, env.Store)[0]; got.Digest != storage.Digest(contents) {
		t.Fatal("切换后未接管新摘要")
	}
	return env
}

func TestOutputInterrupted(t *testing.T) {
	env := loopbackOutputFixture(t)
	entry := commandtest.Entries(t, env.Store)[0]
	for _, args := range []string{"--help", "ls --help", "ls", "show alpha", "current", "current --prompt", "probe alpha", "path", "path alpha", "current --get-context", "ls -o json", "ls -o yaml", "show alpha -o yaml", "show alpha -o json", "current -o json", "current -o yaml", "probe alpha -o yaml", "probe alpha -o json"} {
		t.Run(args, func(t *testing.T) {
			human := !strings.Contains(args, "-o ") && !strings.HasPrefix(args, "path") && !strings.Contains(args, "--get-")
			want := 1
			if human && args != "probe alpha" {
				want = 0
			}
			for _, kind := range []string{"error", "partial", "short"} {
				w := &interruptedStream{at: 1, kind: kind}
				var diag bytes.Buffer
				code := commands.Execute(strings.Fields(args), strings.NewReader(""), w, &diag)
				if code != want || w.calls != 1 || (diag.Len() > 0) != (want == 1) || (!human && diag.String() != "kubenav: cannot write command output\n") {
					t.Fatalf("%s: code=%d writes=%d stderr=%q", kind, code, w.calls, diag.String())
				}
			}
		})
	}
	if got := commandtest.Entries(t, env.Store)[0]; got.Probe.Status == "" || got.Digest != entry.Digest {
		t.Fatal("探测历史或接管摘要丢失")
	}
}

func TestIncompleteMenuDoesNotReadAnswer(t *testing.T) {
	env, _, _ := switchFixture(t, "b")
	for _, cmd := range []string{"use", "import"} {
		for _, kind := range []string{"error", "short"} {
			for _, at := range []int{1, 2, 5} {
				in := strings.NewReader("1\n")
				diag := &interruptedStream{at: at, kind: kind}
				code := commands.Execute([]string{cmd}, in, io.Discard, diag)
				if code != 1 || in.Len() != 2 || diag.calls != at+1 {
					t.Errorf("%s %s #%d: code=%d remaining=%d writes=%d", cmd, kind, at, code, in.Len(), diag.calls)
				}
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(env.Home, ".kube", "config")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("菜单失败后全局默认发生变化：%v", err)
	}
}

func TestOutputFormatMatrix(t *testing.T) {
	env := loopbackOutputFixture(t)
	for _, cmd := range []string{"ls", "show alpha", "current", "probe alpha"} {
		for _, flag := range []string{"--output=go-template", "--output=", "--output= Table ", "", "--output= JsOn ", "--output=YAML"} {
			args := strings.Fields(cmd)
			if flag != "" {
				args = append(args, flag)
			}
			input := strings.NewReader("1\n")
			var out, diag bytes.Buffer
			code := commands.Execute(args, input, &out, &diag)
			rejected := flag == "--output=go-template" || cmd != "ls" && (flag == "--output=" || flag == "--output= Table ")
			want := 0
			if rejected || cmd == "probe alpha" {
				want = 1
			}
			if code != want || input.Len() != 2 || (out.Len() == 0) != rejected || (diag.Len() != 0) != (want != 0) {
				t.Errorf("%q code=%d unread=%d stdout=%d stderr=%d", args, code, input.Len(), out.Len(), diag.Len())
			}
			if cmd == "probe alpha" && rejected && commandtest.Entries(t, env.Store)[0].Probe.Status != "" {
				t.Fatal("非法格式写入探测历史")
			}
		}
	}
}

func TestNamespaceMenuAndResultShortWrite(t *testing.T) {
	env := loopbackOutputFixture(t)
	before := commandtest.Entries(t, env.Store)[0]
	// Peek(1) 允许预读首字节，菜单未完整显示时不得再读取后续答案。
	answer := strings.NewReader("\n")
	in := io.MultiReader(strings.NewReader("1"), answer)
	menu := &failPreviewAt{label: "Choose a namespace", short: true}
	if code := commands.Execute([]string{"ns"}, in, io.Discard, menu); code != 1 || !menu.failed || answer.Len() != 1 || commandtest.Entries(t, env.Store)[0].Digest != before.Digest {
		t.Fatalf("code=%d failed=%v unread=%d", code, menu.failed, answer.Len())
	}
	for _, at := range []int{1, 2} {
		name := []string{"team-a", "team-b"}[at-1]
		w := &interruptedStream{at: at}
		want := "namespace updated, but could not display the result"
		if at == 2 {
			clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
			want = "命名空间已更新，但结果显示失败。"
		}
		var diag bytes.Buffer
		code := commands.Execute([]string{"ns", name}, strings.NewReader(""), w, &diag)
		if !strings.Contains(diag.String(), want) {
			t.Errorf("未说明更新已生效：%q", diag.String())
		}
		data, err := os.ReadFile(env.Store.Path(before.ID))
		if code != 1 || w.calls != at || err != nil || !bytes.Contains(data, []byte(name)) || commandtest.Entries(t, env.Store)[0].Digest != storage.Digest(data) {
			t.Fatalf("code=%d calls=%d err=%v", code, w.calls, err)
		}
	}
}

func TestImportShortWriteStages(t *testing.T) {
	for _, label := range []string{"Select contexts", "Contexts (", "Management info", "Write the previewed changes?", "Saved "} {
		t.Run(label, func(t *testing.T) {
			env := commandtest.Isolate(t)
			path := filepath.Join(env.Home, "source")
			clitest.Put(t, path, commandtest.Config("https://127.0.0.1:1", "test")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
			w := &failPreviewAt{label: label, short: true}
			args := []string{"import", path}
			answer := "1\n"
			if label == "Management info" || label == "Write the previewed changes?" || label == "Saved " {
				args = append(args, "--context", "shared")
				answer = "y\n"
				if label != "Management info" {
					args = append(args, "--no-edit")
				}
			}
			in := strings.NewReader(answer)
			code := commands.Execute(args, in, io.Discard, w)
			if !w.failed {
				t.Fatal("未注入故障")
			}
			if label == "Saved " {
				if code != 0 || in.Len() != 0 || len(commandtest.Entries(t, env.Store)) != 1 {
					t.Fatalf("提交后通知失败：code=%d unread=%d", code, in.Len())
				}
			} else if _, err := os.Stat(env.Root); code != 1 || in.Len() != len(answer) || !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("code=%d unread=%d stat=%v", code, in.Len(), err)
			}
		})
	}
}

func TestRepairShortResultPreservesCommit(t *testing.T) {
	for _, lang := range []string{"en", "zh-CN"} {
		t.Run(lang, func(t *testing.T) {
			testRepairResult(t, lang)
		})
	}
}

func testRepairResult(t *testing.T, lang string) {
	env, entry, candidate := repairCLIFixture(t)
	clitest.Put(t, env.SettingsPath, `{"language":"`+lang+`"}`)
	out := &interruptedStream{at: 1}
	var diag bytes.Buffer
	code := commands.Execute([]string{"repair", entry.ID, "--from", candidate}, strings.NewReader("y\n"), out, &diag)
	want := "entry repaired, but could not display the result"
	if lang == "zh-CN" {
		want = "条目已修复，但结果显示失败。"
	}
	if !strings.Contains(diag.String(), want) {
		t.Errorf("未说明修复已生效：%q", diag.String())
	}
	after := commandtest.Entries(t, env.Store)[0]
	data, err := os.ReadFile(env.Store.Path(entry.ID))
	if code != 1 || out.calls != 1 || err != nil || after.Digest == entry.Digest || after.Digest != storage.Digest(data) {
		t.Fatalf("code=%d writes=%d err=%v", code, out.calls, err)
	}
}
