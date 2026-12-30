package completion_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/ui/completion"
	"github.com/hzhq1255/kubenav/testdata/clitest"
)

func TestCompleteLocalImportPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	for _, path := range []string{
		"项目 A/二层/配置 文件.yaml", "项目 B/other", "项目 A/二层/有空格 ",
		"tree/child/.keep", "tree/分支.yaml", "错误候选\x1b[31m", "错误候选\u202e",
		"前缀甲", "前缀乙", ".隐藏", "资料[red].yaml",
	} {
		clitest.Put(t, filepath.Join(home, path), "此测试不需要合法 kubeconfig")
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
		{home + "/项目 B/o", home + "/项目 B/other", nil, false},
		{"link", "link/", nil, false},
		{"./link//../分", "./link//../分支.yaml", nil, false},
		{".隐", ".隐藏", nil, false},
		{"错误候选", "错误候选", nil, false},
		{"不存在/", "不存在/", nil, true},
		{"项目 A/二层/配置 文件.yaml/", "项目 A/二层/配置 文件.yaml/", nil, true},
		{"\x1b", "\x1b", nil, true},
	} {
		got := completion.ScanLocalPath(t.Context(), tt.input)
		if got.Value != tt.value || !slices.Equal(got.Candidates, tt.candidates) || got.Unavailable != tt.unavailable {
			t.Errorf("complete %q = %#v, want %q, %q, unavailable=%t", tt.input, got, tt.value, tt.candidates, tt.unavailable)
		}
	}
	// 两个长文件名末段不同，窄屏折行不截断或合并任何字素。
	name := strings.Repeat("宽 e\u0301 ", 20) + "区分.yaml "
	lines := completion.PathCandidateLines(name, 60)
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
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	t.Chdir(cwd)
	clitest.Put(t, filepath.Join(home, "home.yaml"), "")
	clitest.Put(t, filepath.Join(cwd, "~", "local.yaml"), "")

	check := func(input, value string, candidates ...string) {
		t.Helper()
		got := completion.ScanLocalPath(t.Context(), input)
		if got.Value != value || !slices.Equal(got.Candidates, candidates) || got.Unavailable {
			t.Errorf("complete %q = %#v, want %q and %q", input, got, value, candidates)
		}
	}
	check("", "")
	check("~", "~/")
	check("~/", "~/home.yaml")
	check("./~", "./~/")
	check("./~/", "./~/local.yaml")

	clitest.Put(t, filepath.Join(cwd, "~alpha"), "")
	check("", "~alpha")
	clitest.Put(t, filepath.Join(cwd, "~beta"), "")
	check("", "", "~alpha", "~beta")
	check("~a", "~alpha")
	check("./~", "./~", "~/", "~alpha", "~beta")
}

func TestLocalImportPathCandidateLimit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	for i := range 50 {
		clitest.Put(t, fmt.Sprintf("配置 alpha %02d.yaml", i), "")
	}
	clitest.Put(t, "配置 beta.yaml", "")
	got := completion.ScanLocalPath(t.Context(), "配")
	if len(got.Candidates) < 2 || len(got.Candidates) >= 50 || got.Value != "配置 " ||
		!strings.Contains(got.Feedback(locale.English, "配").Text, "Some matches are not shown") {
		t.Fatalf("want bounded matches, truncation notice and a prefix considering the omitted match; got %#v", got)
	}
}
