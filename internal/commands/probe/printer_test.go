package probe

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

type countedTargets struct {
	mixedTargets
	queries, observations int
}

func (d *countedTargets) Entries() ([]model.Entry, error) {
	d.queries++
	return d.mixedTargets.Entries()
}

// ProbeEntry 是命令层唯一的探测与历史保存入口。
func (d *countedTargets) ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error) {
	d.observations++
	return d.mixedTargets.ProbeEntry(ctx, id, timeout)
}

func TestMachinePrinterDoesNotRepeatObservation(t *testing.T) {
	for _, tc := range []struct {
		name, format                  string
		queries, observations, prints int
	}{
		{"available", "json", 1, 1, 1},
		{"broken", "yaml", 1, 1, 0},
		{"available", "go-template", 0, 0, 0},
		{"avail", "json", 1, 0, 0},
	} {
		t.Run(tc.name+"/"+tc.format, func(t *testing.T) {
			targets := &countedTargets{}
			failure := errors.New("private printer failure")
			prints := 0
			o := output.New(io.Discard, nil, locale.English).WithMachinePrinter(func(_ io.Writer, value any, _ protocol.Format) error {
				prints++
				rows, ok := value.([]protocol.Probe)
				if !ok || len(rows) != 1 || rows[0].ID == nil || *rows[0].ID != "live" {
					t.Fatal("探测投影错误")
				}
				return failure
			})
			cmd := New(Options{Directory: targets, Observation: targets, Output: o})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{tc.name, "--timeout", "1m", "-o", tc.format})
			err := cmd.Execute()
			if err == nil || errors.Is(err, failure) != (tc.prints == 1) || targets.queries != tc.queries || targets.observations != tc.observations || prints != tc.prints {
				t.Fatalf("err=%v queries=%d observations=%d prints=%d", err, targets.queries, targets.observations, prints)
			}
		})
	}
}
