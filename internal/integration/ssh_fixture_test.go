package integration_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/testdata/sshfixture"
)

// 通过临时 ssh 软链启动本测试程序，保留进程组和取消行为，避免依赖 shell 启动。
func TestMain(m *testing.M) {
	sshfixture.RunControl()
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
