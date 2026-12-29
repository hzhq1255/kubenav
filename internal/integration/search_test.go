package integration_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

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
	if out, code := execute("q\n", "use", "Shared"); code != 2 || !strings.Contains(out, "Ambiguous") {
		t.Fatalf("ambiguous name: %v\n%s", code, out)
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
	if _, code := execute("", "current"); code != 1 {
		t.Fatal("invalid explicit KUBECONFIG fell back to the global default")
	}
}
