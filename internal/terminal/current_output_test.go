package terminal

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/terminal/protocol"
)

func TestCurrentMachineOutputBytes(t *testing.T) {
	env := isolate(t)
	t.Chdir(env.home)
	t.Setenv("KUBECONFIG", "on.yaml")
	source := strings.ReplaceAll(config("https://example.invalid", "unused"), "shared", `"on"`)
	put(t, "on.yaml", strings.Replace(source, ", user: operator, namespace: team", "", 1))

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
		code := Execute([]string{"current", "-o", format}, strings.NewReader(""), &out, &diag)
		if code != 0 || diag.Len() != 0 || out.String() != want {
			t.Errorf("%s: code=%d stderr=%q stdout=%q want=%q", format, code, diag.String(), out.String(), want)
		}
	}
}

func TestCurrentMachineIndependentReferences(t *testing.T) {
	entry := &catalog.Entry{ID: "id-a", Name: "dev"}
	global := &catalog.Entry{ID: "id-b", Name: "prod"}
	for _, cur := range []activation.Current{
		{Managed: entry}, {Global: global}, {Managed: entry, Global: global},
	} {
		got := protocol.Current(cur)
		if (got.Entry == nil) != (cur.Managed == nil) || got.Entry != nil && *got.Entry != (protocol.EntryRef{ID: "id-a", Name: "dev"}) {
			t.Errorf("entry=%+v managed=%+v", got.Entry, cur.Managed)
		}
		if (got.GlobalDefault == nil) != (cur.Global == nil) || got.GlobalDefault != nil && *got.GlobalDefault != (protocol.EntryRef{ID: "id-b", Name: "prod"}) {
			t.Errorf("globalDefault=%+v global=%+v", got.GlobalDefault, cur.Global)
		}
	}
}
