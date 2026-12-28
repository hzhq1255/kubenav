package terminal

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestSSHBatchParentTermination(t *testing.T) {
	if os.Getenv("KN_TEST_BATCH_PARENT") == "1" {
		os.Exit(Execute([]string{"import", "--ssh", "fixture", "--remote-path", "/config"}, os.Stdin, os.Stdout, os.Stderr))
	}
	env := isolate(t)
	ssh := filepath.Join(env.home, "bin", "ssh")
	put(t, ssh, `#!/bin/sh
set -eu
[ "$3" = BatchMode=yes ] || exit 10
echo $$ > "$HOME/ssh.pid"
exec /bin/sleep 30
`)
	if err := os.Chmod(ssh, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSSHBatchParentTermination$")
	cmd.Env = []string{"KN_TEST_BATCH_PARENT=1", "HOME=" + env.home, "PATH=" + filepath.Dir(ssh), "KUBENAV_HOME=" + env.root}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	var pid int
	for pid == 0 {
		if ctx.Err() != nil {
			t.Fatal("非交互 SSH 未启动")
		}
		data, err := os.ReadFile(filepath.Join(env.home, "ssh.pid"))
		if err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		}
		if pid == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if pid <= 1 {
		t.Fatal("模拟 SSH 的 PID 无效")
	}
	defer func() {
		if group, err := syscall.Getpgid(pid); err == nil && group == pid {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}()
	// 只通知 CLI，不向它的进程组或已独立建会话的 SSH 发送信号。
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("CLI 退出后独立 SSH 仍在运行: %v", err)
	}
	if ctx.Err() != nil || cmd.ProcessState.ExitCode() != 2 {
		t.Errorf("期望 CLI 取消退出，得到 %v", cmd.ProcessState)
	}
	if len(entries(t, env.store)) != 0 {
		t.Fatal("终止读取后写入了库")
	}
}

// 只接受本次主进程创建的路径。所有读取缺少复用参数或改用直连都会失败。
func sshSourceFixture(t *testing.T) (sandbox, importing.Importer, importing.ImportSource) {
	t.Helper()
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("TMPDIR", ".")
	t.Setenv("PATH", env.home+"/bin")
	put(t, "bin/ssh", `#!/bin/sh
set -eu
[ "$SSH_ASKPASS_REQUIRE" = never ] && [ -z "$SSH_ASKPASS" ] || exit 9
case "$1" in
  -oForkAfterAuthentication=no) [ "$#" = 2 ] && [ "$2" = -V ] || exit 8; exit 0;;
  -M) echo master >> events; echo $$ > master.pid; echo "$5" > path; : > "$5"; exec /bin/sleep 30;;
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
	importer := newApp(env.home, env.store).importer.WithSSHHandoff(func(_ context.Context, connect func(int) error) error {
		return connect(-1)
	})
	return env, importer, importing.ImportSource{Kind: importing.SSHHost, Locator: "fixture", Path: "link/../config"}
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
	draft, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{Name: "keep"}, interaction.ImportSelection{Names: []string{"shared"}})
	if err != nil || len(problems) != 0 {
		t.Fatalf("导入失败: %v %v", err, problems)
	}
	checkSSHReads(t, reads)
	plan, _, err := importer.PlanImport(draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := plan.Commit(); err != nil || len(result.IDs) != 1 {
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
	if result, err := plan.Commit(); err != nil || len(result.IDs) != 1 {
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
	selection := interaction.ImportSelection{Choose: func(string, []importing.SourceContext) ([]string, error) { return nil, interaction.ErrCancelled }}
	if _, _, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatal("选择取消未传回", err)
	}
	checkSSHReads(t, "master bind config")
	selection = interaction.ImportSelection{Names: []string{"missing"}}
	if _, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("不存在的 context 未拒绝")
	}
	checkSSHReads(t, "master bind config")
	put(t, "config", "invalid")
	if _, problems, err := interaction.CollectImport(ctx, importer, source, model.Metadata{}, selection); err != nil || len(problems) != 1 {
		t.Fatal("主文件解析失败未传回")
	}
	checkSSHReads(t, "master bind config")
	if len(entries(t, env.store)) != 0 {
		t.Fatal("取消或失败后写入了库")
	}
}

func TestSSHContextMenuInputHandoff(t *testing.T) {
	if os.Getenv("KN_TEST_SSH_MENU") == "1" {
		os.Exit(Execute([]string{"import", "--ssh", "fixture", "--remote-path", "/config", "--no-edit"}, os.Stdin, os.Stdout, os.Stderr))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, input string
		exit        int
	}{
		{"interrupt", "", 2},
		{"reject", "1\nn\n", 2},
		{"accept", "1\ny\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := isolate(t)
			ssh := filepath.Join(env.home, "bin", "ssh")
			put(t, ssh, `#!/bin/sh
set -eu
[ "$3" = BatchMode=yes ] && [ "$9" = fixture ] && [ "${10}" = "cat < '/config'" ] || exit 10
exec /bin/cat "$HOME/config"
`)
			if err := os.Chmod(ssh, 0700); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(env.home, "config"), config("https://fixture.invalid", "synthetic")+
				"- name: second\n  context: {cluster: cluster, user: operator}\n")
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSSHContextMenuInputHandoff$")
			cmd.Env = []string{"KN_TEST_SSH_MENU=1", "HOME=" + env.home, "PATH=" + filepath.Dir(ssh), "KUBENAV_HOME=" + env.root}
			var out bytes.Buffer
			cmd.Stdout = &out
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			diag, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cancel()
					_ = cmd.Wait()
				}
			}()
			// 等实际菜单输出后再发送信号。保持管道打开，避免 EOF 代替中断。
			reader := bufio.NewReader(diag)
			var menu strings.Builder
			for !strings.HasSuffix(menu.String(), "): ") {
				b, err := reader.ReadByte()
				if err != nil {
					t.Fatalf("未收到上下文提示：%v %q", err, menu.String())
				}
				menu.WriteByte(b)
			}
			if !strings.Contains(menu.String(), "1. second") || !strings.Contains(menu.String(), "2. shared *") || !strings.HasSuffix(menu.String(), "default 2): ") {
				t.Fatalf("缺少多上下文菜单：%q", menu.String())
			}
			if tc.input == "" {
				err = cmd.Process.Signal(os.Interrupt)
			} else {
				_, err = io.WriteString(in, tc.input)
			}
			if err != nil {
				t.Fatal(err)
			}
			rest, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			waitErr := cmd.Wait()
			if ctx.Err() != nil || cmd.ProcessState.ExitCode() != tc.exit || out.Len() != 0 {
				t.Fatalf("exit=%v wait=%v ctx=%v stdout=%q stderr=%q", cmd.ProcessState, waitErr, ctx.Err(), out.String(), rest)
			}
			if bytes.Contains(rest, []byte("Write the previewed changes?")) != (tc.input != "") {
				t.Fatalf("确认提示与选择状态不符：%q", rest)
			}
			if tc.exit == 2 {
				if _, err := os.Stat(env.root); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("取消后创建了活动库：%v", err)
				}
			} else if rows := entries(t, env.store); len(rows) != 1 || rows[0].Context != "second" {
				t.Fatal("确认后应只写入所选上下文")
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
	if canAuthenticateSSH(in, out) {
		t.Fatal("管道允许交互")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := sshChoiceReader{ctx, bufio.NewReader(in), int(in.Fd())}
	if _, err := out.WriteString("1\ny\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(reader).ReadString('\n'); err != nil || line != "1\n" {
		t.Fatal("选择输入读取失败")
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if line, err := reader.in.ReadString('\n'); err != nil || line != "y\n" {
		t.Fatal("写入确认内容发生变化")
	}
	cancel()
	if _, err := reader.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatal("取消未中止编号选择")
	}
}
