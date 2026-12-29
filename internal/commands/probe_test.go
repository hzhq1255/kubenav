package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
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
		if code := Execute(args, input, &out, &diag); code != 1 || out.Len() != 0 || diag.Len() == 0 || input.Len() != 2 {
			t.Errorf("无效参数 %v: exit=%d stdout=%d stderr=%d", args, code, out.Len(), diag.Len())
		}
	}
}

type failedProbeDirectory struct{ environment.Directory }

func (failedProbeDirectory) Entries() ([]model.Entry, error) {
	return nil, errors.New("private-entries")
}

func (failedProbeDirectory) Item(string) (environment.Item, error) {
	return environment.Item{}, errors.New("private-item")
}

type failedProbeCatalog struct{ failedProbeDirectory }

func (failedProbeCatalog) Catalog() ([]environment.Item, error) {
	return nil, errors.New("private-catalog")
}

func TestProbeMachineDiagnosticLines(t *testing.T) {
	env, _, _ := importListFixtures(t)
	items := commandtest.Entries(t, env.Store)
	for _, item := range items {
		clitest.Put(t, env.Store.Path(item.ID), "private-broken-yaml")
	}
	var out, diag bytes.Buffer
	code := Execute([]string{"probe", "--all", "-o", "json"}, strings.NewReader(""), &out, &diag)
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

func TestCLIProbeTargetReadDiagnostics(t *testing.T) {
	env, _, _ := importListFixtures(t)
	a := testApp(env, locale.English)
	a.directory = failedProbeCatalog{}
	for _, args := range [][]string{{"Alpha"}, {"--all"}, {"--all", "-o", "json"}} {
		cmd := probecmd.New(a.probeOptions())
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != interaction.ErrProbeTargets {
			t.Fatalf("目标读取未返回安全诊断：%v", args)
		}
	}
}
