package integration_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestCurrentMachineOutputBytes(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Chdir(env.Home)
	t.Setenv("KUBECONFIG", "on.yaml")
	source := strings.ReplaceAll(commandtest.Config("https://example.invalid", "unused"), "shared", `"on"`)
	clitest.Put(t, "on.yaml", strings.Replace(source, ", user: operator, namespace: team", "", 1))

	// 固定 v0.4.5 的输出，包含 YAML 中容易被解释为布尔值的 context。
	for format, want := range map[string]string{
		"json": `{
  "configPaths": [
    "on.yaml"
  ],
  "effective": {
    "cluster": "cluster",
    "context": "on",
    "namespace": "default",
    "namespaceImplicit": true,
    "server": "https://example.invalid",
    "user": ""
  },
  "entry": null,
  "globalDefault": null,
  "scope": "environment"
}
`,
		"yaml": `configPaths:
- on.yaml
effective:
  cluster: cluster
  context: "on"
  namespace: default
  namespaceImplicit: true
  server: https://example.invalid
  user: ""
entry: null
globalDefault: null
scope: environment
`,
	} {
		var out, diag bytes.Buffer
		code := commands.Execute([]string{"current", "-o", format}, strings.NewReader(""), &out, &diag)
		if code != 0 || diag.Len() != 0 || out.String() != want {
			t.Errorf("%s: code=%d stderr=%q stdout=%q want=%q", format, code, diag.String(), out.String(), want)
		}
	}
}
