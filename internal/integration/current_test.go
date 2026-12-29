package integration_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/wiring"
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

func TestCurrentNarrowSessionKeepsDetailsInLastScreen(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("KUBENAV_SESSION", "")
	if err := os.Unsetenv("KUBENAV_SESSION"); err != nil {
		t.Fatal(err)
	}
	clitest.AllowColor(t)
	tmp := filepath.Join(env.Home, strings.Repeat("研发e\u0301", 12), strings.Repeat("namespace", 10))
	if err := os.MkdirAll(tmp, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)

	const name, namespace = "当前环境e\u0301", "session-team"
	input := filepath.Join(env.Home, "original.yaml")
	clitest.Put(t, input, commandtest.Config("https://session.example.invalid", "synthetic"))
	invoke(t, "y\n", "import", "--no-edit", "--name", name, input)
	id := commandtest.Entries(t, env.Store)[0].ID
	invoke(t, "", "use", id)
	owner := wiring.Bind(env.Home, env.Store).Runtime
	session, err := owner.Open("session", activation.SwitchTarget{ID: id}, namespace)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(session); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("KUBECONFIG", session.Path)
	t.Setenv("KUBENAV_SESSION", session.ID)

	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		code := presentation.Bilingual(lang, "en", "zh-CN")
		clitest.Put(t, env.SettingsPath, fmt.Sprintf(`{"language":%q}`, code))
		for _, width := range []int{60, 80, 120} {
			t.Run(fmt.Sprintf("%s/%d", code, width), func(t *testing.T) {
				run := func(args ...string) string {
					t.Helper()
					out := &clitest.Screen{Width: width}
					var diag bytes.Buffer
					if status := commands.Execute(append([]string{"current"}, args...), strings.NewReader(""), out, &diag); status != 0 || diag.Len() != 0 {
						t.Fatalf("current %v：exit=%d, stderr=%q", args, status, diag.String())
					}
					return out.String()
				}
				plain := clitest.Plain(run())
				t.Setenv("NO_COLOR", "")
				if got := run(); got != plain || strings.ContainsRune(got, '\x1b') {
					t.Errorf("NO_COLOR 改变了文本内容或仍有控制序列：\n%s", got)
				}
				if got := run("--prompt"); got != name+"\nshared\n"+namespace+"\n" {
					t.Errorf("窄终端布局改变了 --prompt 输出：%q", got)
				}

				lines := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
				for _, line := range lines {
					if render.Width(line) > width {
						t.Errorf("输出超过 %d 字格：%q", width, line)
					}
				}
				wantCount := 4 // 配置路径、上下文来源、集群来源和用户来源。
				if width == 60 {
					wantCount = 1
					// 保留最后一行给下一条 shell 提示符。
					tail := strings.Join(lines[max(0, len(lines)-17):], "\n")
					for _, want := range []string{name, namespace, presentation.Bilingual(lang, "Isolated shell", "独立会话")} {
						if !strings.Contains(tail, want) {
							t.Errorf("60×18 最后一屏缺少 %q：\n%s", want, tail)
						}
					}
				}
				if got := strings.Count(clitest.WithoutWhitespace(plain), session.Path); got != wantCount {
					t.Errorf("%d 列下完整配置路径出现 %d 次，预期 %d 次：\n%s", width, got, wantCount, plain)
				}
			})
		}

		nonTTY := invoke(t, "", "current")
		if strings.Count(nonTTY, session.Path) != 4 || strings.ContainsRune(nonTTY, '\x1b') {
			t.Errorf("%s：管道输出应保留四个完整来源值，不添加控制序列：\n%s", code, nonTTY)
		}
	}
}

func TestCurrentNarrowKeepsDistinctSourceReferences(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("NO_COLOR", "")
	contextPath := filepath.Join(env.Home, "context.yaml")
	refPath := filepath.Join(env.Home, "references.yaml")
	clitest.Put(t, contextPath, `apiVersion: v1
kind: Config
current-context: shared
contexts:
- name: shared
  context: {cluster: cluster, user: operator, namespace: team}
`)
	refs, _, _ := strings.Cut(commandtest.Config("https://example.invalid", "synthetic"), "contexts:\n")
	clitest.Put(t, refPath, strings.ReplaceAll(refs, "current-context: shared\n", ""))
	t.Setenv("KUBECONFIG", contextPath+string(os.PathListSeparator)+refPath)

	out := &clitest.Screen{Width: 60}
	var diag bytes.Buffer
	if status := commands.Execute([]string{"current"}, strings.NewReader(""), out, &diag); status != 0 || diag.Len() != 0 {
		t.Fatalf("current：exit=%d, stderr=%q", status, diag.String())
	}
	displayed := clitest.WithoutWhitespace(out.String())
	for _, path := range []string{contextPath, refPath} {
		if strings.Count(displayed, path) != 1 {
			t.Errorf("应恰好一次显示完整配置路径 %q：\n%s", path, out.String())
		}
	}
	for _, want := range []string{"Effective context from: Config source 1", "Cluster from: Config source 2", "User from: Config source 2"} {
		if !strings.Contains(displayed, clitest.WithoutWhitespace(want)) {
			t.Errorf("缺少来源关系 %q：\n%s", want, out.String())
		}
	}
}

func TestCurrentNarrowSourceFoldPreservesSpaces(t *testing.T) {
	const width = 60
	for _, code := range []string{"en", "zh-CN"} {
		t.Run(code, func(t *testing.T) {
			env := commandtest.Isolate(t)
			t.Chdir(env.Home)
			clitest.AllowColor(t)
			clitest.Put(t, env.SettingsPath, fmt.Sprintf(`{"language":%q}`, code))

			prefix := func(number int) string {
				if code == "en" {
					return fmt.Sprintf("\n  Config source %d: ", number)
				}
				return fmt.Sprintf("\n  配置来源（优先级 %d）：\n    ", number)
			}
			label := prefix(3)
			valueIndent := label[strings.LastIndex(label, "\n")+1:]
			stem := strings.Repeat("研发e\u0301", 4)
			// 首行最后一格和下一行的第一格都属于文件名，不是排版空格。
			edge := stem + strings.Repeat("x", width-render.Width(valueIndent+stem)-1) + " "
			const nextLine = " 续段e\u0301.yaml"
			left, right := strings.Repeat("a", 30), strings.Repeat("b", 12)
			paths := []string{left + "  " + right, left + " " + right, edge + nextLine}
			for _, path := range paths {
				clitest.Put(t, path, commandtest.Config("https://example.invalid", "synthetic"))
			}
			t.Setenv("KUBECONFIG", strings.Join(paths, string(os.PathListSeparator)))

			run := func() string {
				t.Helper()
				out := &clitest.Screen{Width: width}
				var diag bytes.Buffer
				if status := commands.Execute([]string{"current"}, strings.NewReader(""), out, &diag); status != 0 || diag.Len() != 0 {
					t.Fatalf("current：exit=%d, stderr=%q", status, diag.String())
				}
				return out.String()
			}
			plain := clitest.Plain(run())
			t.Setenv("NO_COLOR", "")
			if got := run(); got != plain || strings.ContainsRune(got, '\x1b') {
				t.Errorf("NO_COLOR 改变了折行或路径空格：%q", got)
			}
			for i, path := range paths {
				_, after, found := strings.Cut(plain, prefix(i+1))
				if !found {
					t.Errorf("缺少来源 %d：%q", i+1, plain)
					continue
				}
				got, rest, _ := strings.Cut(after, "\n")
				for _, line := range strings.Split(rest, "\n") {
					chunk, continuation := strings.CutPrefix(line, "    ")
					if !continuation {
						break
					}
					got += chunk
				}
				if got != path {
					t.Errorf("来源 %d：折行后路径为 %q，预期 %q", i+1, got, path)
				}
			}
			if !strings.Contains(plain, prefix(3)+edge+"\n    "+nextLine+"\n") {
				t.Errorf("路径空格未准确保留在折行边界：%q", plain)
			}
			nonTTY := invoke(t, "", "current")
			for _, path := range paths {
				if !strings.Contains(nonTTY, " "+path+"\n") && !strings.Contains(nonTTY, "："+path+"\n") {
					t.Errorf("管道输出未保留未折行路径 %q：%q", path, nonTTY)
				}
			}
		})
	}
}
