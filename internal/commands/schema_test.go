package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestSchemaOffline(t *testing.T) {
	env := commandtest.Isolate(t)
	want := make(map[string]string)
	for _, name := range []string{"ls", "show", "current", "probe"} {
		help := invoke(t, "", name, "--help")
		if !strings.Contains(help, "--schema") || !strings.Contains(help, "offline") {
			t.Fatalf("%s: %s", name, help)
		}
		want[name] = invoke(t, "", name, "--schema")
	}
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	for name, schema := range want {
		if !strings.Contains(clitest.WithoutWhitespace(invoke(t, "", name, "--help")), "离线输出JSONSchema") ||
			invoke(t, "", name, "--schema") != schema {
			t.Fatalf("%s: 帮助未翻译或 Schema 随语言变化", name)
		}
	}
	// 即使无法初始化库、读取设置或定位 HOME，也不应触发任何业务查询。
	t.Setenv("KUBENAV_HOME", "/")
	t.Setenv("HOME", "")
	clitest.Put(t, env.SettingsPath, "{")
	for name, schema := range want {
		var out, diag bytes.Buffer
		if code := Execute([]string{name, "--schema"}, strings.NewReader(""), &out, &diag); code != 0 ||
			out.String() != schema || diag.Len() != 0 {
			t.Fatalf("%s: code=%d stderr=%q", name, code, diag.String())
		}
	}
}

func TestSchemaHelpWidths(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	root := (app{}).cobraRoot()
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		for name, usage := range map[string]string{
			"ls":      "Print the JSON Schema offline; use alone. Array of entries; status is not live.",
			"show":    "Print the JSON Schema offline; use alone. One ls entry, no target needed.",
			"current": "Print the JSON Schema offline; use alone. entry and globalDefault may each be null.",
			"probe":   "Print the JSON Schema offline; use alone. Results form an array; success does not prove identity.",
		} {
			for _, width := range []int{60, 80, 120} {
				out := &clitest.Screen{Width: width}
				writeCommandHelp(out, lang, find(root, name))
				help := out.String()
				if strings.Contains(help, "\x1b") || !strings.Contains(clitest.WithoutWhitespace(help), clitest.WithoutWhitespace(lang.Text(usage))) {
					t.Errorf("%s %d: %q", name, width, help)
				}
				for _, line := range strings.Split(help, "\n") {
					if render.Width(line) > width {
						t.Errorf("%s %d: %q", name, width, line)
					}
				}
			}
		}
	}
}

func TestSchemaArguments(t *testing.T) {
	commandtest.Isolate(t)
	t.Setenv("HOME", "")
	conflicts := [][]string{
		{"probe", "--all=bad", "--schema"}, {"probe", "--schema", "--all=bad"},
		{"probe", "--timeout=bad", "--schema"}, {"ls", "--unknown", "--schema"},
		{"show", "dev", "--schema"}, {"ls", "--schema", "--group", "a"},
		{"ls", "--status=", "--schema"}, {"ls", "--schema", "--tag", "dev"},
		{"current", "--get-user", "--schema"}, {"current", "--schema", "--prompt"},
		{"probe", "--schema", "--all"}, {"probe", "--timeout=5s", "--schema"},
		{"probe", "--schema", "dev"}, {"show", "--schema=false"},
	}
	for _, name := range []string{"ls", "show", "current", "probe"} {
		conflicts = append(conflicts, []string{name, "-o", "json", "--schema"}, []string{name, "--schema", "--output=yaml"})
	}
	for _, args := range conflicts {
		var out bytes.Buffer
		if _, err := run(args, strings.NewReader(""), &out, io.Discard); !errors.Is(err, cli.ErrSyntax) || out.Len() != 0 {
			t.Fatalf("%v: err=%v stdout=%q", args, err, out.String())
		}
	}
	for _, args := range [][]string{{"show", "--", "--schema"}, {"ls", "--group", "--schema"}, {"run", "id", "--", "cmd", "--schema"}} {
		if handled, err := offlineSchema(io.Discard, args); handled || err != nil {
			t.Fatalf("不应截获字面参数 %v: %v", args, err)
		}
	}
}

func TestSchemaLiteralFlagDiagnostic(t *testing.T) {
	env := commandtest.Isolate(t)
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	for _, args := range [][]string{{"ls", "--group", "--schema", "--bogus"}, {"ls", "--group=--schema", "--bogus"}} {
		var out, diag bytes.Buffer
		if code := Execute(args, strings.NewReader(""), &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "参数无效") {
			t.Fatalf("%v: code=%d stderr=%q", args, code, diag.String())
		}
	}
}

func TestSchemaOutputContract(t *testing.T) {
	commandtest.Isolate(t)
	type property struct {
		Description string                  `json:"description"`
		OneOf       []struct{ Type string } `json:"oneOf"`
	}
	type definition struct {
		Properties           map[string]property
		Required             []string
		AdditionalProperties *bool
	}
	type document struct {
		Dialect string                `json:"$schema"`
		Defs    map[string]definition `json:"$defs"`
		Ref     string                `json:"$ref"`
		Items   struct {
			Ref string `json:"$ref"`
		}
	}
	docs := map[string]document{}
	// 取自 v0.5.2 的离线输出，避免 ls 和 show 一起改名时仍通过一致性检查。
	catalog := []string{"catalogMachineEntry", "catalogMachineProbe", "catalogMachineSource"}
	for _, tc := range []struct {
		name, ref, itemRef string
		defs               []string
	}{
		{"ls", "", "#/$defs/catalogMachineEntry", catalog},
		{"show", "#/$defs/catalogMachineEntry", "", catalog},
		{"current", "#/$defs/currentMachineOutput", "", []string{"currentMachineEffective", "currentMachineOutput", "entryRef"}},
		{"probe", "", "#/$defs/machineProbe", []string{"machineProbe", "machineProbeAttempt", "machineProbeAuthentication", "machineProbeService"}},
	} {
		name := tc.name
		var doc document
		if err := json.Unmarshal([]byte(invoke(t, "", name, "--schema")), &doc); err != nil ||
			doc.Dialect != "https://json-schema.org/draft/2020-12/schema" || len(doc.Defs) == 0 {
			t.Fatalf("%s: 无效 Schema: %v", name, err)
		}
		if doc.Ref != tc.ref || doc.Items.Ref != tc.itemRef {
			t.Errorf("%s: $ref=%q items.$ref=%q，期望 %q、%q", name, doc.Ref, doc.Items.Ref, tc.ref, tc.itemRef)
		}
		if len(doc.Defs) != len(tc.defs) {
			t.Errorf("%s: $defs 数量为 %d，期望 %d", name, len(doc.Defs), len(tc.defs))
		}
		for _, typ := range tc.defs {
			if _, ok := doc.Defs[typ]; !ok {
				t.Errorf("%s: 缺少历史定义 %s", name, typ)
			}
		}
		for typ, def := range doc.Defs {
			if def.AdditionalProperties != nil && !*def.AdditionalProperties {
				t.Errorf("%s.%s 不应拒绝后续兼容新增的字段", name, typ)
			}
			for field, p := range def.Properties {
				if !slices.Contains(def.Required, field) || p.Description == "" {
					t.Errorf("%s.%s 缺少必填约束或字段说明", typ, field)
				}
			}
		}
		docs[name] = doc
	}
	if docs["ls"].Items.Ref == "" || docs["ls"].Items.Ref != docs["show"].Ref || !reflect.DeepEqual(docs["ls"].Defs, docs["show"].Defs) {
		t.Fatal("ls 元素和 show 必须共用定义")
	}
	for _, tc := range []struct{ cmd, typ, field string }{
		{"current", "currentMachineOutput", "entry"}, {"current", "currentMachineOutput", "globalDefault"},
		{"probe", "machineProbe", "id"}, {"probe", "machineProbeAttempt", "httpStatus"},
	} {
		choices := docs[tc.cmd].Defs[tc.typ].Properties[tc.field].OneOf
		if len(choices) != 2 || choices[1].Type != "null" {
			t.Errorf("%s.%s 必须允许 null", tc.typ, tc.field)
		}
	}
}
