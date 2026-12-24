package catalog

import (
	"strings"
	"testing"
)

func TestProbeOutcomeLifecycle(t *testing.T) {
	e := Entry{ID: strings.Repeat("a", 32), Digest: strings.Repeat("b", 64), Context: "dev", Name: "dev"}
	for _, outcome := range []ProbeOutcome{ProbeUnknown, ProbeFailed, ProbePassed} {
		history := Probe{Status: "available", Version: "v1.30.0", Outcome: outcome}
		e.Probe = history
		e.SetMetadata(Metadata{Name: "renamed", Tags: []string{"team"}})
		if err := e.Validate(); err != nil || e.Probe != history {
			t.Fatalf("编辑管理信息不能改变探测历史：%+v，%v", e.Probe, err)
		}
		e.ReplaceConfig(strings.Repeat("c", 64))
		if e.Probe != (Probe{}) {
			t.Fatal("替换配置后仍有旧探测历史")
		}
	}
	e.Probe.Outcome = 3
	if e.Validate() == nil {
		t.Fatal("不能接受三态以外的结论")
	}
}
