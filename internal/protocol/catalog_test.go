package protocol_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

func TestCatalogMachineProbeTimeAndProblem(t *testing.T) {
	at := time.Date(2026, 12, 15, 7, 20, 0, 123000000, time.UTC)
	item := environment.Item{
		Entry: model.Entry{
			ID: "0123456789abcdef0123456789abcdef", Name: "prod", Context: "prod",
			Probe: model.Probe{Time: at, Status: kube.Available, Version: "v1.35.0"},
		},
		ConfigProblem: fmt.Errorf("broken reference"),
	}
	var out bytes.Buffer
	if err := protocol.WriteEntries(&out, []environment.Item{item}, "", func(string) string { return "/tmp/config.yaml" }, protocol.JSON); err != nil {
		t.Fatal(err)
	}
	var got []protocol.Entry
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Probe.Time != "2026-12-15T07:20:00.123Z" ||
		got[0].Probe.Status != kube.Available || got[0].Status != kube.Invalid ||
		got[0].ConfigProblem != "broken reference" {
		t.Fatalf("unexpected machine fields: %+v", got)
	}
}
