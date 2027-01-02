package integration_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
	"sigs.k8s.io/yaml"
)

func TestListFilters(t *testing.T) {
	commandtest.ImportListFixtures(t, invoke)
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
	env, alphaPath, betaPath := commandtest.ImportListFixtures(t, invoke)
	byName := make(map[string]string)
	for _, entry := range commandtest.Entries(t, env.Store) {
		byName[entry.Name] = entry.ID
	}

	var stdout, stderr bytes.Buffer
	if code := commands.Execute([]string{"ls", "-o", "json"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("ls exit %d", code)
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
	if code := commands.Execute([]string{"ls", "-o", "json"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("ls exit %d", code)
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got[0].GlobalDefault || got[1].GlobalDefault {
		t.Fatalf("global default should be marked only on Alpha: %+v", got)
	}
}

func TestCatalogListMarksGlobalDefaultNotSession(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, fixture := range []struct{ name, server string }{
		{"生产", "https://prod.example.invalid"},
		{"staging", "https://staging.example.invalid"},
	} {
		source := filepath.Join(env.Home, fixture.name+".yaml")
		clitest.Put(t, source, commandtest.Config(fixture.server, "test-only"))
		invoke(t, "y\n", "import", "--no-edit", "--name", fixture.name, source)
	}
	invoke(t, "", "use", "生产")
	session := strings.TrimSpace(invoke(t, "", "path", "staging"))
	t.Setenv("KUBECONFIG", session)

	for _, tt := range []struct{ locale, legend string }{{"en", "* = global default"}, {"zh-CN", "* 表示全局默认"}} {
		t.Run(tt.locale, func(t *testing.T) {
			clitest.Put(t, env.SettingsPath, `{"language":"`+tt.locale+`"}`)
			out := invoke(t, "", "ls")
			if !strings.Contains(out, "\n* 生产") || !strings.Contains(out, "\n  staging") ||
				strings.Contains(out, tt.legend) || strings.Count(out, "* ") != 1 {
				t.Fatalf("只应标记全局默认，不应追加图例：\n%s", out)
			}
			help := invoke(t, "", "ls", "--help")
			for _, want := range []string{tt.legend, "24", "kubenav show", "kubenav probe", "--namespace"} {
				if !strings.Contains(help, want) {
					t.Errorf("ls 帮助缺少 %q：%s", want, help)
				}
			}
			if filtered := invoke(t, "", "ls", "staging"); !strings.Contains(filtered, "staging") || strings.Contains(filtered, "*") {
				t.Errorf("全局默认不在筛选结果中时不应标记其他行：\n%s", filtered)
			}
		})
	}

	for _, item := range commandtest.Entries(t, env.Store) {
		if out := invoke(t, "", "show", item.ID); !strings.Contains(out, item.ID) ||
			!strings.Contains(out, "shared") || !strings.Contains(out, "operator") {
			t.Errorf("show 应保留 ID、上下文和用户引用：\n%s", out)
		}
	}
}
