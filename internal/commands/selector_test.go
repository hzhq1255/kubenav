package commands

import (
	"bufio"
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestSwitchMenuShowsNamesWithoutFullIDs(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"alpha", "beta"} {
		path := filepath.Join(env.Home, name+".yaml")
		clitest.Put(t, path, commandtest.Config("https://"+name+".example.invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	output, err := attempt("q\n")
	if !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("取消切换菜单: %v", err)
	}
	for _, want := range []string{"Global default", "1. alpha", "2. beta", "https://alpha.example.invalid", "https://beta.example.invalid"} {
		if !strings.Contains(output, want) {
			t.Errorf("切换菜单缺少 %q: %s", want, output)
		}
	}
	for _, row := range commandtest.Entries(t, env.Store) {
		if strings.Contains(output, row.ID) {
			t.Errorf("切换菜单显示了完整 ID: %s", output)
		}
	}
}

func TestNumberedPickerRejectsHiddenNumbersAndKeepsExplicitID(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"Alpha", "Beta"} {
		path := filepath.Join(env.Home, name+".yaml")
		clitest.Put(t, path, commandtest.Config("https://api."+strings.ToLower(name)+".invalid", "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", name, path)
	}
	var alpha string
	for _, entry := range commandtest.Entries(t, env.Store) {
		if entry.Name == "Alpha" {
			alpha = entry.ID
		}
	}
	if alpha == "" {
		t.Fatal("缺少 Alpha 条目")
	}
	for _, query := range []string{"/Beta", "/nothing"} {
		var out, stderr bytes.Buffer
		err := run([]string{"use"}, strings.NewReader(query+"\n1\n"), &out, &stderr)
		if err == nil || err.Error() != "invalid selection" || out.Len() != 0 {
			t.Fatalf("%s 后不能执行旧编号：err=%v, stdout=%q", query, err, out.String())
		}
		if query == "/nothing" && !strings.Contains(stderr.String(), "/ to clear") {
			t.Errorf("零匹配应提示恢复操作：%s", stderr.String())
		}
	}
	var menu bytes.Buffer
	a := newApp(env.Home, env.Store)
	a.terminal = true // 输入来自用户，但菜单写入普通 writer，触发行式回退。
	a.console = console.Console{In: bufio.NewReader(strings.NewReader("/api.beta.invalid\n1\n2\n")), Out: &menu}
	got, err := a.picker().Entry("")
	if err != nil || got.Name != "Beta" || !strings.Contains(menu.String(), "Invalid selection.") {
		t.Fatalf("API 搜索应匹配 Beta，拒绝 Alpha 后就地重试: %+v %v\n%s", got, err, &menu)
	}
	a.console.In.Reset(strings.NewReader("/nothing\n" + alpha + "\n"))
	got, err = a.picker().Entry("")
	if err != nil || got.ID != alpha {
		t.Fatalf("完整 ID 应独立于菜单过滤: ID=%q, err=%v", got.ID, err)
	}
	a.console.In.Reset(strings.NewReader("/nothing\n/\n1\n"))
	got, err = a.picker().Entry("")
	if err != nil || got.ID != alpha {
		t.Fatalf("/ 应清除搜索，恢复原编号: ID=%q, err=%v", got.ID, err)
	}
}
