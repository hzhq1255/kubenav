package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/importing"
)

// 通过临时 ssh 软链启动本测试程序，保留进程组和取消行为，避免依赖 shell 启动。
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "ssh" && os.Getenv("KN_TEST_SSH_STARTED") != "" {
		if err := serveTestSSH(os.Args[len(os.Args)-1]); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func serveTestSSH(command string) error {
	switch {
	case strings.HasPrefix(command, "cd -P "):
		_, err := fmt.Fprintln(os.Stdout, "/root/.kube")
		return err
	case strings.Contains(command, "token.txt"):
		if err := os.WriteFile(os.Getenv("KN_TEST_SSH_STARTED"), nil, 0600); err != nil {
			return err
		}
		time.Sleep(30 * time.Second)
		return nil
	default:
		data, err := os.ReadFile(os.Getenv("KN_TEST_SSH_SOURCE"))
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(data)
		return err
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
