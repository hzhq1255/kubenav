package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

type mixedTargets struct {
	environment.Directory
	probe.Observation
}

func (mixedTargets) Entries() ([]model.Entry, error) {
	return []model.Entry{{ID: "missing", Name: "broken"}, {ID: "ok", Name: "success"}, {ID: "live", Name: "available"}}, nil
}

func (mixedTargets) ProbeEntry(_ context.Context, id string, timeout time.Duration) (kube.Result, error) {
	if id == "ok" {
		return kube.Result{Status: kube.Available}, nil
	}
	if id == "live" && timeout == time.Minute {
		return kube.Result{Status: kube.Available}, errors.New("private save error")
	}
	return kube.Result{}, errors.New("private read error")
}

func TestHumanBatchRendersAllRowsBeforeReturningFailure(t *testing.T) {
	var out bytes.Buffer
	targets := mixedTargets{}
	cmd := New(Options{Directory: targets, Observation: targets, Output: output.New(&out, nil, locale.English)})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"--all", "--timeout", "1m"})
	err := cmd.Execute()
	if err == nil || err.Error() != "one or more checks did not succeed" || strings.Contains(out.String(), "private") {
		t.Fatalf("err=%v output=%q", err, out.String())
	}
	text := out.String()
	for _, want := range []string{"Probe results", "broken", "Service: not checked", "Problem: cannot probe this target",
		"available", "Service: available", "Problem: could not save probe history"} {
		_, rest, ok := strings.Cut(text, want)
		if !ok {
			t.Fatalf("缺少或顺序错误 %q：%q", want, out.String())
		}
		text = rest
	}
}

func TestMachineBatchSeparatesResultsAndDiagnostics(t *testing.T) {
	var out bytes.Buffer
	targets := mixedTargets{}
	cmd := New(Options{Directory: targets, Observation: targets, Output: output.New(&out, nil, locale.English)})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"--all", "--timeout", "1m", "-o", "json"})
	err := cmd.Execute()
	if lines := errs.Diagnostics(err); len(lines) != 2 ||
		lines[0].Target() != "missing" || lines[1].Target() != "live" ||
		strings.Contains(err.Error()+out.String(), "private") {
		t.Fatal("应按目标顺序返回两条脱敏诊断")
	}
	var rows []protocol.Probe
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 2 ||
		rows[0].ID == nil || *rows[0].ID != "ok" || !rows[0].Success ||
		rows[1].ID == nil || *rows[1].ID != "live" || !rows[1].Success {
		t.Fatal("只应输出已取得的实时结果，保存失败不应改变结论")
	}
}
