package integration_test

import (
	"os"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/sshfixture"
)

// 通过临时 ssh 软链启动本测试程序，保留进程组和取消行为，避免依赖 shell 启动。
func TestMain(m *testing.M) {
	sshfixture.RunControl()
	os.Exit(m.Run())
}
