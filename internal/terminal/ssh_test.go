package terminal

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
)

// 只接受本次主进程创建的路径。所有读取缺少复用参数或改用直连都会失败。
func sshSourceFixture(t *testing.T) (sandbox, importconfig.Importer, importconfig.ImportSource) {
	t.Helper()
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("TMPDIR", ".")
	t.Setenv("PATH", env.home+"/bin")
	put(t, "bin/ssh", `#!/bin/sh
set -eu
[ "$SSH_ASKPASS_REQUIRE" = never ] && [ -z "$SSH_ASKPASS" ] || exit 9
case "$1" in
  -M) echo master >> events; echo "$5" > path; : > "$5"; exec /bin/sleep 30;;
  -F) [ "$2" = /dev/null ] && [ "$3" = -S ] && [ "$4" = "$(/bin/cat path)" ] && [ -e "$4" ] || exit 10;;
  *) echo fallback >> events; exit 11;;
esac
[ "$5" = -oBatchMode=yes ] && [ "$6" = -oProxyCommand=/usr/bin/false ] || exit 12
if [ "$7" = -O ]; then [ "$8" = check ]; exit; fi
[ "$7" = -T ] && [ "$8" = -- ] && [ "$9" = fixture ] || exit 13
case "${10}" in
  "cd -P './link/../' && pwd -P") echo bind >> events; echo /fixed;;
  "cat < '/fixed/config'") echo config >> events; /bin/cat config;;
  "cat < '/fixed/client.crt'") echo cert >> events; /bin/cat cert;;
  "cat < '/fixed/client.key'") echo key >> events; /bin/cat key;;
  *) exit 14;;
esac
`)
	if err := os.Chmod("bin/ssh", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "config", strings.Replace(config("https://fixture.invalid", "unused"), `token: "unused"`, "client-certificate: client.crt, client-key: client.key", 1)+"- name: second\n  context: {cluster: cluster, user: operator}\n")
	put(t, "cert", "fixture-cert")
	put(t, "key", "fixture-key")
	importer := importconfig.New(env.home, env.store).WithSSHHandoff(func(_ context.Context, connect func() error) error {
		return connect()
	})
	return env, importer, importconfig.ImportSource{Kind: importconfig.SSHHost, Locator: "fixture", Path: "link/../config"}
}

func checkSSHReads(t *testing.T, want string) {
	t.Helper()
	events, err := os.ReadFile("events")
	if err != nil || strings.Join(strings.Fields(string(events)), " ") != want {
		t.Fatalf("SSH 读取顺序: %q, %v", events, err)
	}
	if dirs, err := filepath.Glob("kn-*"); err != nil || len(dirs) > 0 {
		t.Fatal("读取结束后控制目录仍存在")
	}
	put(t, "events", "")
}

func TestSSHImportAndRefreshShareControl(t *testing.T) {
	env, importer, source := sshSourceFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	const reads = "master bind config cert key"
	draft, problems, err := collectImport(ctx, importer, source, catalog.Metadata{Name: "keep"}, importSelection{names: []string{"shared"}})
	if err != nil || len(problems) != 0 {
		t.Fatalf("导入失败: %v %v", err, problems)
	}
	checkSSHReads(t, reads)
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := plan.Commit(); err != nil || count != 1 {
		t.Fatal("写入失败", err)
	}
	old := entries(t, env.store)[0]
	before, err := os.ReadFile(env.store.Path(old.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("key"); err != nil {
		t.Fatal(err)
	}
	plan, problems, err = importer.PlanRefresh(ctx, old.ID)
	if err != nil || len(problems) != 1 || plan.HasChanges() {
		t.Fatal("引用失败仍允许写入")
	}
	checkSSHReads(t, reads)
	after, err := os.ReadFile(env.store.Path(old.ID))
	if err != nil || string(before) != string(after) || entries(t, env.store)[0].Digest != old.Digest {
		t.Fatal("失败刷新修改了配置或摘要")
	}
	put(t, "key", "rotated")
	plan, problems, err = importer.PlanRefresh(ctx, old.ID)
	if err != nil || len(problems) != 0 || !plan.HasChanges() {
		t.Fatal("刷新失败", err)
	}
	checkSSHReads(t, reads)
	if count, err := plan.Commit(); err != nil || count != 1 {
		t.Fatal("刷新写入失败", err)
	}
	got := entries(t, env.store)[0]
	if got.ID != old.ID || got.Name != old.Name || got.Source != old.Source || got.Digest == old.Digest {
		t.Fatal("刷新未保留来源及管理信息或未更新摘要")
	}
}

func TestSSHSelectionAndOpenFailureReleaseControl(t *testing.T) {
	env, importer, source := sshSourceFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	selection := importSelection{choose: func(string, []importconfig.SourceContext) ([]string, error) { return nil, errCancelled }}
	if _, _, err := collectImport(ctx, importer, source, catalog.Metadata{}, selection); !errors.Is(err, errCancelled) {
		t.Fatal("选择取消未传回", err)
	}
	checkSSHReads(t, "master bind config")
	selection = importSelection{names: []string{"missing"}}
	if _, problems, err := collectImport(ctx, importer, source, catalog.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("不存在的 context 未拒绝")
	}
	checkSSHReads(t, "master bind config")
	put(t, "config", "invalid")
	if _, problems, err := collectImport(ctx, importer, source, catalog.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("主文件解析失败未传回")
	}
	checkSSHReads(t, "master bind config")
	if len(entries(t, env.store)) != 0 {
		t.Fatal("取消或失败后写入了库")
	}
}

type sshTestScreen struct {
	tcell.Screen
	events []string
	fail   string
}

func (s *sshTestScreen) Suspend() error {
	s.events = append(s.events, "suspend")
	if s.fail == "suspend" {
		return errors.New("suspend")
	}
	return nil
}

func (s *sshTestScreen) Resume() error {
	s.events = append(s.events, "resume")
	if s.fail == "resume" {
		return errors.New("resume")
	}
	return nil
}

func TestTUISSHScreenHandoff(t *testing.T) {
	for _, mode := range []string{"ok", "suspend", "connect", "resume"} {
		t.Run(mode, func(t *testing.T) {
			u, err := newTerminalUI(testApp(isolate(t), english))
			if err != nil {
				t.Fatal(err)
			}
			s := &sshTestScreen{Screen: tcell.NewSimulationScreen("UTF-8"), fail: mode}
			u.screen.SetScreen(s)
			done := make(chan error, 1)
			go func() { done <- u.screen.Run() }()
			defer func() {
				u.screen.Stop()
				if err := <-done; err != nil {
					t.Error(err)
				}
			}()
			err = u.withSuspendedScreen(t.Context(), func() error {
				s.events = append(s.events, "connect")
				if mode == "connect" {
					return context.Canceled
				}
				return nil
			})
			want := "suspend connect resume"
			if mode == "suspend" {
				want = "suspend"
			}
			if strings.Join(s.events, " ") != want || (err == nil) != (mode == "ok") || (u.terminalErr != nil) != (mode == "resume") {
				t.Fatalf("终端交接顺序或返回值异常: %v %v", s.events, err)
			}
		})
	}
}

func TestSSHChoiceCancellation(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer out.Close()
	if (app{stdin: in}).canAuthenticateSSH(out) {
		t.Fatal("管道允许交互")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := sshChoiceReader{ctx, bufio.NewReader(in), int(in.Fd())}
	if _, err := out.WriteString("q\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(reader).ReadString('\n'); err != nil || line != "q\n" {
		t.Fatal("选择输入读取失败")
	}
	cancel()
	if _, err := reader.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatal("取消未中止编号选择")
	}
}
