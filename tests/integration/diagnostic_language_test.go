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

func TestLanguagePreservesSelectionAndChildStreams(t *testing.T) {
	env, entry, _ := switchFixture(t, "d")
	var machine string
	for _, language := range []string{"en", "zh-CN"} {
		clitest.Put(t, env.SettingsPath, `{"language":"`+language+`"}`)
		var out, diag bytes.Buffer
		input := strings.NewReader("1\n")
		code := commands.Execute([]string{"use"}, input, &out, &diag)
		path := filepath.Join(env.Home, ".kube", "config")
		dest, err := os.Readlink(path)
		if code != 0 || input.Len() != 0 || err != nil || dest != env.Store.Path(entry.ID) {
			t.Fatalf("%s：选择或提交结果不一致，状态 %d，剩余输入 %d", language, code, input.Len())
		}
		got := invoke(t, "", "current", "-o", "json")
		if language == "en" {
			machine = got
		} else if got != machine {
			t.Fatal("切换界面语言改变了 current JSON")
		}
		out.Reset()
		diag.Reset()
		args := []string{"run", entry.ID, "--", "/bin/sh", "-c", "printf 'Entries\\n'; printf 'Search\\n' >&2; exit 23"}
		code = commands.Execute(args, strings.NewReader(""), &out, &diag)
		if code != 23 || out.String() != "Entries\n" || diag.String() != "Search\n" {
			t.Fatalf("%s：子进程状态或标准流被修改：%d %q %q", language, code, out.String(), diag.String())
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if rows := commandtest.Entries(t, env.Store); len(rows) != 1 || rows[0].Digest != entry.Digest {
			t.Fatal("受管配置摘要发生变化")
		}
	}
}

// 同一来源在不同出口有不同的公开范围；中文诊断不能改变机器字段。
func TestChineseDomainFailures(t *testing.T) {
	env, entry, data := switchFixture(t, "a")
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	check := func(want string, args ...string) {
		t.Helper()
		var out, diag bytes.Buffer
		code := commands.Execute(args, strings.NewReader("y\n"), &out, &diag)
		if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), want) ||
			strings.Contains(diag.String(), "PRIVATE") {
			t.Fatalf("%v：状态 %d，stdout %d 字节，诊断 %q", args, code, out.Len(), diag.String())
		}
	}
	check(`不支持输出格式 "BAD"`, "ls", "-o", "BAD")
	check("无法启动子进程", "run", entry.ID, "--", filepath.Join(env.Home, "PRIVATE"))
	for field, label := range map[string]string{
		"certificate-authority": "CA 证书",
		"client-certificate":    "客户端证书",
		"client-key":            "客户端私钥",
	} {
		pair := field + ": PRIVATE, " + field + "-data: YQ==, "
		key := "token: t"
		if field == "certificate-authority" {
			key = "server: https://a.example.invalid"
		}
		source := filepath.Join(env.Home, field)
		clitest.Put(t, source, strings.Replace(string(data), key, pair+key, 1))
		check(label+"同时设置了路径和内联数据", "import", "--no-edit", source)
	}
	clitest.Put(t, env.Store.Path(entry.ID), "bad: [PRIVATE")
	check("受管条目的 kubeconfig 已失效：kubeconfig 无效", "use", entry.ID)
	check("受管条目的 kubeconfig 已失效：kubeconfig 无效", "run", entry.ID, "--", "false")
	if err := os.Chmod(env.Root+".lock", 0644); err != nil {
		t.Fatal(err)
	}
	check("锁文件无效: 配置库文件必须是权限为 0600 的普通文件", "ls", "-o", "json")
	if err := os.Chmod(env.Root+".lock", 0600); err != nil {
		t.Fatal(err)
	}
	clitest.Put(t, filepath.Join(env.Root, ".transaction", "manifest.json"), "bad: [PRIVATE")
	check("配置库事务清单无效", "ls", "-o", "yaml")
	clitest.Put(t, env.SettingsPath, `{"language": "PRIVATE",`)
	check("配置 JSON 无效 / invalid settings JSON", "ls")
}
