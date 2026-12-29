package integration_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestDirectoryAliasNotice(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	invoke(t, "", "use", "Alpha")
	beta := strings.TrimSpace(invoke(t, "", "path", "Beta"))
	globalDir := filepath.Join(env.Home, ".kube")
	other := filepath.Join(env.Home, "other")
	clitest.Put(t, filepath.Join(globalDir, "ca.crt"), "global CA")
	clitest.Put(t, filepath.Join(other, "ca.crt"), "other CA")
	clitest.Put(t, filepath.Join(env.Home, "ca.crt"), "parent CA")
	alias := filepath.Join(other, "目录 alias")
	if err := os.Symlink(globalDir, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(beta, filepath.Join(other, "config")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, dir, ca, user string
		warn                bool
	}{
		{"alias", alias, "ca.crt", "token: t", false},
		{"different-directory", other, "ca.crt", "token: t", true},
		{"parent-ca", alias, "../ca.crt", "token: t", true},
		{"parent-token-after-ca", alias, "ca.crt", "tokenFile: ../token", true},
		{"same-base-parent", globalDir, "../ca.crt", "token: t", false},
		{"missing-directory", filepath.Join(other, "missing"), "ca.crt", "token: t", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invoke(t, "", "use", "Alpha")
			data := commandtest.NamedConfig("beta-ctx", "https://beta.example.invalid", "")
			clitest.Put(t, beta, strings.NewReplacer("{server:", "{certificate-authority: "+tc.ca+", server:", "token: t", tc.user).Replace(data))
			t.Setenv("KUBECONFIG", filepath.Join(tc.dir, "config"))
			var out, stderr bytes.Buffer
			code := commands.Execute([]string{"use", "Beta"}, strings.NewReader(""), &out, &stderr)
			if code != 0 || !strings.HasPrefix(out.String(), "Switched global default: Beta (") || strings.Contains(stderr.String(), "KUBECONFIG") != tc.warn {
				t.Fatalf("code=%d stdout=%q stderr=%q want warning=%t", code, &out, &stderr, tc.warn)
			}
		})
	}
}
