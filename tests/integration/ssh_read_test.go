package integration_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestSSHImportResolvesRemoteFilesAndPreservesOldEntryOnFailure(t *testing.T) {
	env := commandtest.Isolate(t)
	remote := filepath.Join(env.Home, "mock-remote")
	bindir := filepath.Join(env.Home, "mock-bin")
	trace := filepath.Join(env.Home, "ssh-trace")
	t.Setenv("PATH", bindir)
	t.Setenv("KS_TEST_REMOTE", remote)
	t.Setenv("KS_TEST_SSH_TRACE", trace)
	exe := filepath.Join(bindir, "ssh")
	clitest.Put(t, exe, `#!/bin/sh
set -eu
[ "$#" -eq 10 ] && [ "$1" = -T ] && [ "$3" = BatchMode=yes ] && [ "$8" = -- ] && [ "$9" = deploy@master-alias ] || exit 1
[ "$6" = -oControlMaster=no ] && [ "$7" = -oControlPersist=no ] || exit 1
[ "$SSH_ASKPASS_REQUIRE" = never ] && [ -z "$SSH_ASKPASS" ] || exit 1
if ( : </dev/tty ) 2>/dev/null; then exit 1; fi
printf '%s\n' "${10}" >> "$KS_TEST_SSH_TRACE"
cd "$KS_TEST_REMOTE"
export PATH=/usr/bin:/bin
printf '%s\n' test-diagnostic-secret >&2
exec /bin/sh -c "${10}"
`)
	if err := os.Chmod(exe, 0700); err != nil {
		t.Fatal(err)
	}
	relative := "project 'space'/config;touch injected"
	input := filepath.Join(remote, relative)
	configWithCA := strings.Replace(commandtest.Config("https://ssh.example.invalid", "test-ssh"), "cluster: {server: \"https://ssh.example.invalid\"}", `
  cluster:
    server: https://ssh.example.invalid
    certificate-authority: certificates/my-ca`, 1)
	clitest.Put(t, input, configWithCA)
	certPath := filepath.Join(filepath.Dir(input), "certificates", "my-ca")
	clitest.Put(t, certPath, "test-mock-ca")
	args := []string{"import", "--no-edit", "--ssh", "deploy@master-alias", "--remote-path", "~/" + relative}
	out := invoke(t, "y\n", args...)
	first := commandtest.Entries(t, env.Store)
	if len(first) != 1 || first[0].Source.Kind != "ssh" || first[0].Source.Path != relative {
		t.Fatal("SSH source metadata not preserved")
	}
	log, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{out, string(log), invoke(t, "", "ls", "-o", "json"), invoke(t, "", "show", first[0].ID, "-o", "yaml")} {
		for _, marker := range []string{"test-diagnostic-secret", "test-ssh", "test-mock-ca"} {
			if strings.Contains(text, marker) {
				t.Fatal("SSH 诊断、远端凭据或证书内容进入输出或读取日志")
			}
		}
	}
	data, err := os.ReadFile(env.Store.Path(first[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := kube.Parse(data)
	if err != nil || len(parsed.Clusters["cluster"].CertificateAuthorityData) == 0 || parsed.Clusters["cluster"].CertificateAuthority != "" {
		t.Fatal("remote certificate was not embedded")
	}
	if _, err := os.Stat(filepath.Join(remote, "injected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("remote shell interpreted the source path")
	}
	if err := os.Remove(certPath); err != nil {
		t.Fatal(err)
	}
	args = append([]string{args[0], "--refresh"}, args[1:]...)
	if output, code := execute("y\n", args...); code == 0 || !strings.Contains(output, "cannot read referenced certificate authority") ||
		strings.Contains(output, "test-diagnostic-secret") {
		t.Fatalf("failed remote refresh: %v\n%s", code, output)
	}
	retained, err := os.ReadFile(env.Store.Path(first[0].ID))
	if err != nil || storage.Digest(data) != storage.Digest(retained) || len(commandtest.Entries(t, env.Store)) != 1 {
		t.Fatal("failed SSH refresh modified the existing entry")
	}
	if _, err := os.Stat(trace); err != nil {
		t.Fatal("fake SSH command was not exercised")
	}
}

func TestSSHReadRejectsOversizeOutput(t *testing.T) {
	env := commandtest.Isolate(t)
	bin := filepath.Join(env.Home, "bin")
	mock := filepath.Join(bin, "ssh")
	clitest.Put(t, mock, fmt.Sprintf("#!/bin/sh\nexec /usr/bin/head -c %d /dev/zero\n", kube.MaxConfigBytes+1))
	if err := os.Chmod(mock, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	out, code := execute("", "import", "--no-edit", "--ssh", "test-host", "--remote-path", "/test-config")
	if code == 0 || !strings.Contains(out, "exceeds 16 MiB") || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatalf("SSH limit did not stop import: %v\n%s", code, out)
	}
}

func TestSSHRejectsUnsafePhysicalDirectory(t *testing.T) {
	env := commandtest.LinkedSandbox(t)
	commandtest.MockPathSSH(t, env)
	clitest.Put(t, "bin/ssh", `#!/bin/sh
for arg do :; done
case "$arg" in
  'cd -P '*) /bin/cat response ;;
  *) : > unexpected-read ;;
esac
`)
	for _, response := range []string{"secret\n", "/secret\n/banner\n", "/secret", "/secret/../other\n", "/secret\x00\n", "/secret\xff\n"} {
		clitest.Put(t, "response", response)
		out, code := execute("y\n", "import", "--no-edit", "--ssh", "mock", "--remote-path", "link/../config")
		if code == 0 || !strings.Contains(out, "SSH read failed") || strings.Contains(out, "secret") {
			t.Fatal("unsafe remote response was accepted or exposed")
		}
	}
	if _, err := os.Stat("unexpected-read"); !os.IsNotExist(err) || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("invalid remote directory allowed a file read or write")
	}
}
