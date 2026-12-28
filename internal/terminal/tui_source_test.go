package terminal

import (
	"context"
	"testing"

	"github.com/hzhq1255/kubenav/internal/importing"
)

type handoffRecorder struct {
	importing.Importer
	handoff importing.SSHHandoff
}

func (r handoffRecorder) WithSSHHandoff(handoff importing.SSHHandoff) importing.Importer {
	r.handoff = handoff
	return r
}

func TestTUIRechecksSSHForegroundForEachRead(t *testing.T) {
	checks, foreground := 0, false
	u := terminalUI{backend: tuiBackend{
		importer: handoffRecorder{},
		canAuthenticateSSH: func() bool {
			checks++
			return foreground
		},
	}}
	for _, step := range []struct {
		kind                importing.SourceKind
		foreground, handoff bool
		checks              int
	}{
		{importing.LocalFile, true, false, 0},
		{importing.SSHHost, false, false, 1},
		{importing.SSHHost, true, true, 2},
		{importing.SSHHost, false, false, 3},
		{importing.LocalFile, true, false, 3},
	} {
		foreground = step.foreground
		reads := 0
		err := u.readSource(t.Context(), step.kind, func(_ context.Context, reader importing.Importer) error {
			reads++
			if got := reader.(handoffRecorder).handoff != nil; got != step.handoff {
				t.Fatalf("%s 前台=%t，认证交接=%t", step.kind, foreground, got)
			}
			return nil
		})
		if err != nil || reads != 1 || checks != step.checks {
			t.Fatalf("%s 前台=%t，读取 %d 次，累计检查 %d 次，预期 %d 次，错误 %v", step.kind, foreground, reads, checks, step.checks, err)
		}
	}
}
