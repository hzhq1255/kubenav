package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/protocol"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestProbeMachineInvalidOptions(t *testing.T) {
	commandtest.Isolate(t)
	for _, args := range [][]string{
		{"probe", "-o", "table"}, {"probe", "--output="}, {"probe", "-o", "xml"},
		{"probe", "entry", "--all", "-o", "json"}, {"probe", "--output=yaml", "--timeout", "61s"},
	} {
		var out, diag bytes.Buffer
		input := strings.NewReader("1\n")
		if code := commands.Execute(args, input, &out, &diag); code != 1 || out.Len() != 0 || diag.Len() == 0 || input.Len() != 2 {
			t.Errorf("无效参数 %v: exit=%d stdout=%d stderr=%d", args, code, out.Len(), diag.Len())
		}
	}
}

func TestProbeMachineDiagnosticLines(t *testing.T) {
	env, _, _ := commandtest.ImportListFixtures(t, invoke)
	items := commandtest.Entries(t, env.Store)
	for _, item := range items {
		clitest.Put(t, env.Store.Path(item.ID), "private-broken-yaml")
	}
	var out, diag bytes.Buffer
	code := commands.Execute([]string{"probe", "--all", "-o", "json"}, strings.NewReader(""), &out, &diag)
	lines := strings.Split(strings.TrimSpace(diag.String()), "\n")
	if code != 1 || out.Len() != 0 || len(lines) != 2 || strings.ContainsAny(diag.String(), "�\x1b") {
		t.Fatalf("应逐目标输出两行纯文本诊断：exit=%d lines=%d", code, len(lines))
	}
	for _, item := range items {
		if strings.Contains(lines[0], item.ID) == strings.Contains(lines[1], item.ID) {
			t.Fatal("每项 ID 应仅出现在自己的诊断行")
		}
	}
}

func TestProbeMachineStatusCodes(t *testing.T) {
	commandtest.Isolate(t)
	var schema struct {
		Defs map[string]struct {
			Properties map[string]struct{ Enum []string }
		} `json:"$defs"`
	}
	if err := json.Unmarshal([]byte(invoke(t, "", "probe", "--schema")), &schema); err != nil {
		t.Fatal(err)
	}
	checkEnum := func(typ, field string, values []string) {
		t.Helper()
		enum := schema.Defs[typ].Properties[field].Enum
		slices.Sort(enum)
		slices.Sort(values)
		if !slices.Equal(enum, values) {
			t.Errorf("%s.%s: Schema %v 与输出 %v 不一致", typ, field, enum, values)
		}
	}
	var services, identities []string
	for status, code := range map[string]string{
		kube.Available: "available", kube.Authentication: "authenticationFailed", kube.Forbidden: "permissionDenied",
		kube.InvalidServiceResponse: "invalidServiceResponse", kube.UnexpectedServiceStatus: "unexpectedServiceStatus",
		kube.Invalid: "invalidConfig", kube.TLSError: "tlsError", kube.Timeout: "timeout",
		kube.Network: "networkUnavailable", kube.ExternalAuth: "externalAuthenticationRequired",
	} {
		item := protocol.ProjectProbe("", "", kube.Result{Status: status})
		services = append(services, item.Service.Status)
		if item.Service.Status != code || item.Success != (status == kube.Available) {
			t.Errorf("服务状态 %q: %+v", status, item)
		}
	}
	for status, code := range map[string]string{
		"": "notChecked", kube.Verified: "verified", kube.Unverified: "unverified", kube.Authentication: "failed",
		kube.Forbidden: "permissionDenied", kube.UnsupportedReview: "unsupported", kube.TLSError: "tlsError",
		kube.Timeout: "timeout", kube.Network: "networkUnavailable", kube.Invalid: "invalidConfig",
		kube.InvalidReviewResponse: "invalidReviewResponse", kube.ReviewServerError: "reviewServerError",
		kube.UnexpectedReviewStatus: "unexpectedReviewStatus",
	} {
		item := protocol.ProjectProbe("", "", kube.Result{Status: kube.Available, Identity: status})
		identities = append(identities, item.Authentication.Status)
		if item.Authentication.Status != code || item.Success != (status != kube.Authentication) {
			t.Errorf("认证状态 %q: %+v", status, item)
		}
	}
	checkEnum("machineProbeService", "status", services)
	checkEnum("machineProbeAuthentication", "status", identities)
	checkEnum("machineProbeAttempt", "apiVersion", []string{"v1", "v1beta1", "v1alpha1"})
}

const (
	probePickerName   = "共享集群"
	probePickerOrigin = "https://api.invalid:6443"
	probePickerPath   = "/fake-"
)

func seedProbePicker(t *testing.T) commandtest.Sandbox {
	t.Helper()
	env := commandtest.Isolate(t)
	for i, context := range []string{"西区", "东区"} {
		source := filepath.Join(env.Home, context+".yaml")
		server := probePickerOrigin + probePickerPath + fmt.Sprint(i+1)
		data := strings.ReplaceAll(commandtest.Config(server, "test-token"), "shared", context)
		clitest.Put(t, source, data)
		invoke(t, "y\n", "import", "--no-edit", "--name", probePickerName, source)
	}
	clitest.Put(t, env.SettingsPath, `{"language":"zh-CN"}`)
	return env
}

func TestProbePickerOriginInNumberedStderr(t *testing.T) {
	seedProbePicker(t)
	clitest.AllowColor(t)
	for _, width := range []int{0, 60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			output := clitest.Output{Writer: &stderr, Width: width}
			if width != 0 {
				t.Setenv("NO_COLOR", "")
			}
			if status := commands.Execute([]string{"probe", probePickerName}, strings.NewReader("q\n"), &stdout, output); status != 2 {
				t.Fatalf("两个同名条目应进入编号选择器并可取消，退出码：%d", status)
			}
			if stdout.Len() != 0 || strings.ContainsRune(stderr.String(), '\x1b') {
				t.Fatal("编号菜单只应向 stderr 输出纯文本")
			}
			if strings.Contains(stderr.String(), probePickerPath) {
				t.Error("编号菜单暴露了合成 API 路径")
			}
			for _, want := range []string{"1. " + probePickerName, "2. " + probePickerName, "西区", "东区"} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("编号菜单缺少消歧文本 %q", want)
				}
			}
			if strings.Count(stderr.String(), probePickerOrigin) != 2 {
				t.Error("编号菜单应保留两个条目的 API origin")
			}
			budget := width
			if budget == 0 {
				budget = 80
			}
			for _, line := range strings.Split(stderr.String(), "\n") {
				if render.Width(line) > budget {
					t.Error("编号菜单超出终端字格预算")
				}
			}
		})
	}
}
