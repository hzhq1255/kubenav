package commandtest

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/hzhq1255/kubenav/testdata/clitest"
)

func NamedConfig(context, server, namespace string) string {
	ns := ""
	if namespace != "" {
		ns = ", namespace: " + namespace
	}
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %s
clusters: [{name: c, cluster: {server: %q}}]
users: [{name: u, user: {token: t}}]
contexts: [{name: %s, context: {cluster: c, user: u%s}}]
`, context, server, context, ns)
}

func ImportListFixtures(t *testing.T, invoke func(*testing.T, string, ...string) string) (Sandbox, string, string) {
	t.Helper()
	env := Isolate(t)
	alpha := filepath.Join(env.Home, "alpha.yaml")
	beta := filepath.Join(env.Home, "beta.yaml")
	clitest.Put(t, alpha, NamedConfig("alpha-ctx", "https://alpha.example.invalid", "alpha-ns"))
	clitest.Put(t, beta, NamedConfig("beta-ctx", "https://beta.example.invalid", ""))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Alpha", "--group", "platform", "--tags", "prod,core", alpha)
	invoke(t, "y\n", "import", "--no-edit", "--name", "Beta", "--group", "platform", "--tags", "dev", beta)
	return env, alpha, beta
}
