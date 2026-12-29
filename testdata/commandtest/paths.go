package commandtest

import (
	"os"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"
)

func LinkedSandbox(t *testing.T) Sandbox {
	t.Helper()
	env := Isolate(t)
	t.Chdir(env.Home)
	if err := os.MkdirAll("other/sub", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/sub", "link"); err != nil {
		t.Fatal(err)
	}
	return env
}

func MockPathSSH(t *testing.T, env Sandbox) {
	t.Helper()
	t.Setenv("MOCK_SSH_HOME", ".")
	clitest.Put(t, "bin/ssh", `#!/bin/sh
cd -P "$MOCK_SSH_HOME" || exit 1
for arg do :; done
PATH=/usr/bin:/bin exec /bin/sh -c "$arg"
`)
	if err := os.Chmod("bin/ssh", 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", env.Home+"/bin")
}
