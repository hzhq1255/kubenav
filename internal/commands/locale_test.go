package commands

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestChineseCLIWorkflowLeavesScriptDataUntranslated(t *testing.T) {
	env := commandtest.Isolate(t)
	assertOutput := func(out string, values ...string) {
		t.Helper()
		for _, value := range values {
			if !strings.Contains(out, value) {
				t.Fatalf("missing %q in:\n%s", value, out)
			}
		}
	}
	assertOutput(invoke(t, "", "--help"), "Show the effective kubeconfig")
	if err := os.Remove(env.SettingsPath); err != nil {
		t.Fatal(err)
	}
	assertOutput(invoke(t, "", "--help"), "查看实际生效的配置")
	source := filepath.Join(env.Home, "demo.yaml")
	clitest.Put(t, source, commandtest.Config("https://cli.example.invalid", "test-cli")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	output, err := attempt("1\n"+source+"\nq\n", "import")
	if !errors.Is(err, interaction.ErrCancelled) || err.Error() != "已取消" {
		t.Fatalf("unexpected cancellation: %v", err)
	}
	assertOutput(output, "导入来源", "本地 kubeconfig 路径", "选择上下文")
	output = invoke(t, "\n生产环境\n研发\n标签\n说明\n是\n", "import", source)
	assertOutput(output, "名称", "分组", "导入预览", "直接回车取消", "已保存 1 个条目")
	assertOutput(invoke(t, "", "ls", "--status", "未探测"), "名称", "可用性", "生产环境", "研发", "未知", "24", "probe")
	assertOutput(invoke(t, "", "ls", "--status", "not probed"), "可用性", "生产环境")
	item := commandtest.Entries(t, env.Store)[0]
	assertOutput(invoke(t, "", "show", item.ID), "集群引用：cluster", "描述：说明")
	assertOutput(invoke(t, "", "use", item.ID), "已切换全局默认：生产环境")
	assertOutput(invoke(t, "", "current"), "上下文：shared", "受管条目：生产环境")
	if value := invoke(t, "", "current", "--prompt"); value != "生产环境\nshared\nteam\n" {
		t.Fatalf("unexpected prompt fields: %q", value)
	}
	if value := invoke(t, "", "__complete"); value != item.ID+"\n生产环境\n" {
		t.Fatalf("unexpected completion fields: %q", value)
	}
	if value := invoke(t, "", "path", item.ID); value != env.Store.Path(item.ID)+"\n" {
		t.Fatalf("unexpected path-only env output: %q", value)
	}
	bundle := filepath.Join(env.Home, "bundle.tar.gz")
	assertOutput(invoke(t, "", "backup", bundle), "私有备份已保存", "未加密")
	assertOutput(invoke(t, "是\n", "restore", "--to", filepath.Join(env.Home, "restored"), bundle), "恢复预览", "条目数：1", "已恢复配置库：")
	if _, err := attempt("是\n", "rm", item.ID); err == nil || !strings.Contains(err.Error(), "请先切换再删除") {
		t.Fatalf("expected localized default guard, got %v", err)
	}
	clitest.Put(t, env.SettingsPath, `{"language":"en","futureSetting":true}`)
	assertOutput(invoke(t, "", "ls"), "AVAILABILITY", "unknown", "生产环境")
}
