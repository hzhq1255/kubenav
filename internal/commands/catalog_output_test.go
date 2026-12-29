package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
	"sigs.k8s.io/yaml"
)

func namedConfig(context, server, namespace string) string {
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

func importListFixtures(t *testing.T) (commandtest.Sandbox, string, string) {
	t.Helper()
	env := commandtest.Isolate(t)
	alpha := filepath.Join(env.Home, "alpha.yaml")
	beta := filepath.Join(env.Home, "beta.yaml")
	clitest.Put(t, alpha, namedConfig("alpha-ctx", "https://alpha.example.invalid", "alpha-ns"))
	clitest.Put(t, beta, namedConfig("beta-ctx", "https://beta.example.invalid", ""))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Alpha", "--group", "platform", "--tags", "prod,core", alpha)
	invoke(t, "y\n", "import", "--no-edit", "--name", "Beta", "--group", "platform", "--tags", "dev", beta)
	return env, alpha, beta
}

func TestListFilters(t *testing.T) {
	importListFixtures(t)
	for _, tt := range []struct {
		name string
		args []string
		want []string
		deny []string
	}{
		{name: "tag and comma", args: []string{"--tag", "prod,core"}, want: []string{"Alpha"}, deny: []string{"Beta"}},
		{name: "repeated tag is AND", args: []string{"--tag", "prod", "--tag", "dev"}, deny: []string{"Alpha", "Beta"}},
		{name: "namespace", args: []string{"--namespace", "alpha-ns"}, want: []string{"Alpha"}, deny: []string{"Beta"}},
		{name: "implicit default namespace", args: []string{"--namespace", "default"}, want: []string{"Beta"}, deny: []string{"Alpha"}},
		{name: "context", args: []string{"--context", "beta-ctx"}, want: []string{"Beta"}, deny: []string{"Alpha"}},
		{name: "combined with query", args: []string{"--group", "PLATFORM", "--tag", "dev", "be"}, want: []string{"Beta"}, deny: []string{"Alpha"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out := invoke(t, "", append([]string{"ls"}, tt.args...)...)
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("缺少 %q：\n%s", want, out)
				}
			}
			for _, deny := range tt.deny {
				if strings.Contains(out, deny) {
					t.Errorf("不应包含 %q：\n%s", deny, out)
				}
			}
		})
	}
}

func TestListMachineOutput(t *testing.T) {
	env, alphaPath, betaPath := importListFixtures(t)
	byName := make(map[string]string)
	for _, entry := range commandtest.Entries(t, env.Store) {
		byName[entry.Name] = entry.ID
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"ls", "-o", "json"}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("machine output wrote stderr: %q", stderr.String())
	}
	var got []protocol.Entry
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Alpha" || got[1].Name != "Beta" {
		t.Fatalf("unexpected order or size: %+v", got)
	}
	alpha, beta := got[0], got[1]
	if alpha.ID != byName["Alpha"] || alpha.ConfigPath != env.Store.Path(alpha.ID) ||
		alpha.Source.Kind != "file" || alpha.Source.Locator != alphaPath ||
		alpha.Namespace != "alpha-ns" || alpha.NamespaceImplicit ||
		alpha.Status != "not probed" || alpha.Probe.Status != "" || alpha.GlobalDefault {
		t.Fatalf("unexpected Alpha fields: %+v", alpha)
	}
	if beta.Source.Locator != betaPath || beta.Namespace != "default" || !beta.NamespaceImplicit ||
		beta.Status != "not probed" || !reflect.DeepEqual(beta.Tags, []string{"dev"}) {
		t.Fatalf("unexpected Beta fields: %+v", beta)
	}
	if alpha.Tags == nil || alpha.Dependencies == nil || beta.Tags == nil || beta.Dependencies == nil {
		t.Fatal("empty arrays should encode as [] rather than null")
	}

	yamlOut := invoke(t, "", "ls", "--output", "yaml")
	var fromYAML []protocol.Entry
	if err := yaml.Unmarshal([]byte(yamlOut), &fromYAML); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, fromYAML) {
		t.Fatalf("YAML and JSON disagree:\nJSON: %+v\nYAML: %+v", got, fromYAML)
	}

	invoke(t, "", "use", "Alpha")
	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"ls", "-o", "json"}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got[0].GlobalDefault || got[1].GlobalDefault {
		t.Fatalf("global default should be marked only on Alpha: %+v", got)
	}
}

func TestListMachineOutputEmptyAndInvalid(t *testing.T) {
	commandtest.Isolate(t)
	if out := invoke(t, "", "ls", "-o", "json"); out != "[]\n" {
		t.Fatalf("empty library should be an empty JSON array, got %q", out)
	}
	if out := invoke(t, "", "ls", "-o", "yaml"); out != "[]\n" {
		t.Fatalf("empty library should be an empty YAML sequence, got %q", out)
	}
	if out, err := attempt("", "ls", "-o", "xml"); err == nil || !strings.Contains(err.Error(), "unsupported output format") {
		t.Fatalf("invalid format: %v\n%s", err, out)
	}
	if out := invoke(t, "", "ls"); !strings.Contains(out, "The library is empty") || strings.Contains(out, `"id"`) {
		t.Fatalf("table output should keep the human empty state:\n%s", out)
	}
}
