package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestImportCancelledAndInvalidSources(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, input := range []string{"", "q\n", "unknown\n", "local\n", "local\n\n", "ssh\nexample.invalid\n/cancel\n", "legacy\n"} {
		if out, err := attempt(input, "import"); err == nil || strings.Contains(out, "Saved") {
			t.Fatalf("unexpected import: %q", out)
		}
	}
	path := filepath.Join(env.Home, "invalid.yaml")
	for _, user := range []string{`{client-certificate: missing}`, `{client-key: missing}`, `{client-key-data: YWJj}`, `{exec: {command: ""}}`, `{client-key: key, client-key-data: YWJj}`} {
		clitest.Put(t, path, strings.Replace(commandtest.Config("https://invalid.example", "private"), `{token: "private"}`, user, 1))
		if out, err := attempt("y\n", "import", "--no-edit", path); err == nil || strings.Contains(out, "Saved") {
			t.Fatalf("invalid auth accepted: %s", user)
		}
	}
	if len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("rejected imports changed library")
	}
}

func TestImportPreviewDuplicatesRefreshAndLegacy(t *testing.T) {
	env := commandtest.Isolate(t)
	server := "https://same.example.invalid"
	path := filepath.Join(env.Home, "source.yaml")
	clitest.Put(t, path, commandtest.Config(server, "test-original")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	if out, err := attempt("all\n\n\n\n\n/cancel\n", "import", path); !errors.Is(err, interaction.ErrCancelled) || strings.Contains(out, "Saved") {
		t.Fatalf("form cancellation: %v\n%s", err, out)
	}
	if _, err := os.Stat(env.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancel created a library: %v", err)
	}
	out := invoke(t, "all\nShared\nteam-red\nwest,smoke\noriginal description\n\n\n\n\ny\n", "import", path)
	if !strings.Contains(out, "Saved 2 entries") {
		t.Fatal(out)
	}
	// 上下文按字母顺序展示；用原始上下文名定位已入库的 shared。
	original := commandtest.Entries(t, env.Store)
	idx := slices.IndexFunc(original, func(entry model.Entry) bool { return entry.Context == "shared" })
	if len(original) != 2 || idx < 0 {
		t.Fatalf("expected two independent contexts; got %d", len(original))
	}
	old := original[idx]
	invoke(t, "Shared\nteam-red\nwest,smoke\noriginal description\ny\n", "edit", old.ID)
	for _, entry := range original {
		if _, err := kube.ReadFile(env.Store.Path(entry.ID)); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(env.Store.Path(entry.ID)); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("credential file has unsafe permissions: %v, %v", info, err)
		}
	}
	if out := invoke(t, "", "import", "--all-contexts", "--no-edit", path); strings.Count(out, "skip:") != 2 {
		t.Fatalf("duplicate was not skipped: %s", out)
	}
	copyPath := filepath.Join(env.Home, "identical-copy.yaml")
	clitest.Put(t, copyPath, commandtest.Config(server, "test-original"))
	if out := invoke(t, "", "import", "--no-edit", copyPath); !strings.Contains(out, "skip:") {
		t.Fatalf("identical config from a second path was not skipped: %s", out)
	}
	legacy := filepath.Join(env.Home, ".kube", "config-other")
	clitest.Put(t, legacy, commandtest.Config(server, "test-different-auth"))
	defaultLink := filepath.Join(env.Home, ".kube", "config")
	if err := os.Symlink("config-other", defaultLink); err != nil {
		t.Fatal(err)
	}
	invoke(t, "y\n", "import", "--legacy", "--no-edit", "--name", "Shared")
	if all := commandtest.Entries(t, env.Store); len(all) != 3 {
		t.Fatalf("same context/user/API from a different source must remain independent: %d", len(all))
	}
	if target, err := os.Readlink(defaultLink); err != nil || target != "config-other" {
		t.Fatalf("legacy import changed default: %s (%v)", target, err)
	}
	clitest.Put(t, path, strings.Replace(commandtest.Config(server, "test-original"), "cluster: cluster", "cluster: missing", 1))
	if _, err := attempt("y\n", "import", "--refresh", "--no-edit", path); err == nil {
		t.Fatal("invalid refresh unexpectedly succeeded")
	}
	before, err := os.ReadFile(env.Store.Path(old.ID))
	if err != nil || storage.Digest(before) != old.Digest {
		t.Fatal("failed refresh changed original config")
	}
	clitest.Put(t, path, commandtest.Config(server, "test-refreshed"))
	if _, err := attempt("n\n", "import", "--refresh", "--no-edit", path); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("refresh confirmation: %v", err)
	}
	invoke(t, "y\n", "import", "--refresh", "--no-edit", "--name", "not applied", path)
	all := commandtest.Entries(t, env.Store)
	idx = slices.IndexFunc(all, func(entry model.Entry) bool { return entry.ID == old.ID })
	if len(all) != 3 || idx < 0 {
		t.Fatal("refresh created or removed an entry")
	}
	fresh := all[idx]
	if fresh.Digest == old.Digest || fresh.Name != "Shared" || fresh.Group != "team-red" ||
		fresh.Description != "original description" || !slices.Equal(fresh.Tags, []string{"west", "smoke"}) {
		t.Fatal("refresh did not update config while preserving management information")
	}
}

func TestSearchAmbiguityAndEffectiveCurrent(t *testing.T) {
	env := commandtest.Isolate(t)
	servers := []string{"https://one.example.invalid", "https://two.example.invalid"}
	for i, server := range servers {
		path := filepath.Join(env.Home, fmt.Sprintf("source-%d", i))
		clitest.Put(t, path, commandtest.Config(server, "test-token"))
		invoke(t, "y\n", "import", "--no-edit", "--name", "Shared", "--group", "blue", "--tags", "west", path)
	}
	all := commandtest.Entries(t, env.Store)
	out := invoke(t, "", "ls", "--group", "BLUE", "bl wst")
	if strings.Count(out, "\n  Shared ") != 2 || strings.Count(out, "Group: blue") != 2 || strings.Count(out, "Tags: west") != 2 {
		t.Fatalf("search by group and tag did not match:\n%s", out)
	}
	for _, server := range servers {
		if strings.Count(out, "API Server: "+server+"\n") != 1 {
			t.Fatalf("search results must include both matching entries; missing or duplicate API address %q:\n%s", server, out)
		}
	}
	if out := invoke(t, "", "ls", "--group", "other", "bl wst"); strings.Contains(out, "Shared") {
		t.Fatalf("group filter should exclude nonmatching entries:\n%s", out)
	}
	if out := invoke(t, "", "ls", "--group", "BLUE", "bl nonexistent"); strings.Contains(out, "Shared") {
		t.Fatalf("search should exclude entries that match the group but not the query:\n%s", out)
	}
	if out, err := attempt("q\n", "use", "Shared"); !errors.Is(err, interaction.ErrCancelled) || !strings.Contains(out, "Ambiguous") {
		t.Fatalf("ambiguous name: %v\n%s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(env.Home, ".kube", "config")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelled selection changed the default")
	}
	invoke(t, "", "use", all[0].ID)
	out = invoke(t, "", "current")
	if !strings.Contains(out, "Managed entry: Shared") || !strings.Contains(out, all[0].ID) {
		t.Fatal(out)
	}
	left, right := filepath.Join(env.Home, "external-context"), filepath.Join(env.Home, "external-auth")
	clitest.Put(t, left, `apiVersion: v1
kind: Config
current-context: outside
contexts:
- name: outside
  context: {cluster: cluster, user: operator, namespace: merged}
`)
	clitest.Put(t, right, commandtest.Config("https://outside.example.invalid", "test-external"))
	t.Setenv("KUBECONFIG", left+":"+right)
	out = invoke(t, "", "current")
	for _, want := range []string{"Context: outside", "Namespace: merged", left, right, "https://outside.example.invalid"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Managed entry:") || !strings.Contains(out, "Outside the library") {
		t.Fatal("library-external merged config was assigned a managed ID")
	}
	t.Setenv("KUBECONFIG", left)
	if _, err := attempt("", "current"); err == nil {
		t.Fatal("invalid explicit KUBECONFIG fell back to the global default")
	}
}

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
	if strings.Contains(out, "test-diagnostic-secret") {
		t.Fatal("SSH stderr was unexpectedly exposed")
	}
	first := commandtest.Entries(t, env.Store)
	if len(first) != 1 || first[0].Source.Kind != "ssh" || first[0].Source.Path != relative {
		t.Fatal("SSH source metadata not preserved")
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
	if output, err := attempt("y\n", args...); err == nil || !strings.Contains(output, "cannot read referenced certificate authority") ||
		strings.Contains(output, "test-diagnostic-secret") {
		t.Fatalf("failed remote refresh: %v\n%s", err, output)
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
	out, err := attempt("", "import", "--no-edit", "--ssh", "test-host", "--remote-path", "/test-config")
	if err == nil || !strings.Contains(out, "exceeds 16 MiB") || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatalf("SSH limit did not stop import: %v\n%s", err, out)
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
		out, err := attempt("y\n", "import", "--no-edit", "--ssh", "mock", "--remote-path", "link/../config")
		if err == nil || !strings.Contains(out, "SSH read failed") || strings.Contains(out+err.Error(), "secret") {
			t.Fatal("unsafe remote response was accepted or exposed")
		}
	}
	if _, err := os.Stat("unexpected-read"); !os.IsNotExist(err) || len(commandtest.Entries(t, env.Store)) != 0 {
		t.Fatal("invalid remote directory allowed a file read or write")
	}
}
