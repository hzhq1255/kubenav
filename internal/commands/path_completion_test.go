package commands

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func TestCompleteLocalImportPath(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	for _, path := range []string{
		"项目 A/二层/配置 文件.yaml", "项目 B/other", "项目 A/二层/有空格 ",
		"tree/child/.keep", "tree/分支.yaml", "错误候选\x1b[31m", "错误候选\u202e",
		"前缀甲", "前缀乙", ".隐藏", "资料[red].yaml",
	} {
		put(t, filepath.Join(env.home, path), "此测试不需要合法 kubeconfig")
	}
	if err := os.Symlink("tree/child", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		input, value string
		candidates   []string
		unavailable  bool
	}{
		{"", "", []string{"link/", "tree/", "前缀乙", "前缀甲", "资料[red].yaml", "项目 A/", "项目 B/"}, false},
		{"项", "项目 ", []string{"项目 A/", "项目 B/"}, false},
		{"前缀", "前缀", []string{"前缀乙", "前缀甲"}, false},
		{"./项目 A", "./项目 A/", nil, false},
		{"项目 A/二", "项目 A/二层/", nil, false},
		{"项目 A/二层/配", "项目 A/二层/配置 文件.yaml", nil, false},
		{"项目 A/二层/有", "项目 A/二层/有空格 ", nil, false},
		{"~/项目 A/二", "~/项目 A/二层/", nil, false},
		{"~", "~/", nil, false},
		{env.home + "/项目 B/o", env.home + "/项目 B/other", nil, false},
		{"link", "link/", nil, false},
		{"./link//../分", "./link//../分支.yaml", nil, false},
		{".隐", ".隐藏", nil, false},
		{"错误候选", "错误候选", nil, false},
		{"不存在/", "不存在/", nil, true},
		{"项目 A/二层/配置 文件.yaml/", "项目 A/二层/配置 文件.yaml/", nil, true},
		{"\x1b", "\x1b", nil, true},
	} {
		got := presentation.ScanLocalPath(t.Context(), tt.input)
		if got.Value != tt.value || !slices.Equal(got.Candidates, tt.candidates) || got.Unavailable != tt.unavailable {
			t.Errorf("complete %q = %#v, want %q, %q, unavailable=%t", tt.input, got, tt.value, tt.candidates, tt.unavailable)
		}
	}
	// 两个长文件名末段不同，窄屏折行不截断或合并任何字素。
	name := strings.Repeat("宽 e\u0301 ", 20) + "区分.yaml "
	lines := presentation.PathCandidateLines(name, 60)
	var got strings.Builder
	for _, line := range lines {
		if render.Width(line) > 60 {
			t.Errorf("too wide: %q", line)
		}
		got.WriteString(strings.TrimPrefix(line, presentation.Indent))
	}
	if got.String() != `"`+name+`"` || len(lines) < 2 {
		t.Fatalf("path wrap changed filename: %q", got.String())
	}
}

func TestCompleteLocalImportPathTilde(t *testing.T) {
	env := isolate(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	put(t, filepath.Join(env.home, "home.yaml"), "")
	put(t, filepath.Join(cwd, "~", "local.yaml"), "")

	check := func(input, value string, candidates ...string) {
		t.Helper()
		got := presentation.ScanLocalPath(t.Context(), input)
		if got.Value != value || !slices.Equal(got.Candidates, candidates) || got.Unavailable {
			t.Errorf("complete %q = %#v, want %q and %q", input, got, value, candidates)
		}
	}
	check("", "")
	check("~", "~/")
	check("~/", "~/home.yaml")
	check("./~", "./~/")
	check("./~/", "./~/local.yaml")

	put(t, filepath.Join(cwd, "~alpha"), "")
	check("", "~alpha")
	put(t, filepath.Join(cwd, "~beta"), "")
	check("", "", "~alpha", "~beta")
	check("~a", "~alpha")
	check("./~", "./~", "~/", "~alpha", "~beta")
}

func TestLocalImportPathCandidateLimit(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	for i := range 50 {
		put(t, fmt.Sprintf("配置 alpha %02d.yaml", i), "")
	}
	put(t, "配置 beta.yaml", "")
	got := presentation.ScanLocalPath(t.Context(), "配")
	if len(got.Candidates) < 2 || len(got.Candidates) >= 50 || got.Value != "配置 " ||
		!strings.Contains(got.Feedback(locale.English, "配").Text, "Some matches are not shown") {
		t.Fatalf("want bounded matches, truncation notice and a prefix considering the omitted match; got %#v", got)
	}
}

func TestCLIImportPathNonTTY(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("NO_COLOR", "")
	put(t, "团队 dir/本地 文件.yaml", config("https://local.invalid", "synthetic"))
	for _, term := range []string{"xterm-256color", "dumb"} {
		t.Setenv("TERM", term)
		var out, stderr bytes.Buffer
		args := []string{"import", "--no-edit", "--all-contexts"}
		if code := Execute(args, strings.NewReader("1\n团队 dir/本\t\n"), &out, &stderr); code != 1 {
			t.Fatalf("typed Tab triggered completion: code=%d stderr=%s", code, &stderr)
		}
		if code := Execute(args, strings.NewReader("1\n团队 dir/本地 文件.yaml\nn\n"), &out, &stderr); code != 2 {
			t.Fatalf("cancel: code=%d stderr=%s", code, &stderr)
		}
		if _, err := os.Stat(env.root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancel created a library: %v", err)
		}
		if out.Len() != 0 || strings.Contains(stderr.String(), "Tab") || strings.Contains(stderr.String(), "\x1b") {
			t.Fatalf("non-TTY streams changed: stdout=%q stderr=%q", &out, &stderr)
		}
	}
	var out, stderr bytes.Buffer
	args := []string{"import", "--no-edit", "--all-contexts"}
	if code := Execute(args, strings.NewReader("1\n团队 dir/本地 文件.yaml\ny\n"), &out, &stderr); code != 0 || len(entries(t, env.store)) != 1 {
		t.Fatalf("line input did not import: code=%d stderr=%s", code, &stderr)
	}
}
