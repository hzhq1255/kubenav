package rm

import (
	"bytes"
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type blockedPlanner struct {
	id, env string
	err     error
}

func (p *blockedPlanner) PlanRemoval(id, env string) (activation.RemovalPlan, error) {
	p.id, p.env = id, env
	return blockedPlan{}, p.err
}

func TestBlockedRemovalStillPreviewsWithoutConfirming(t *testing.T) {
	t.Setenv("KUBECONFIG", "first:second")
	blocked := errors.New("blocked")
	planner := &blockedPlanner{err: blocked}
	var preview, result bytes.Buffer
	cmd := New(Options{
		Choose: func(string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected"}}, nil
		},
		Planner: planner,
		Out:     &result, ErrOut: &preview, Lang: locale.English,
		Confirm: func(string) error { t.Fatal("阻断时不应确认"); return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"demo"})
	want := "Delete entry\n  Name: demo\n  ID: selected\n  Config file: /managed/demo\n  API Server: https://api.invalid\n"
	if err := cmd.Execute(); err != blocked || preview.String() != want || result.Len() != 0 {
		t.Fatalf("preview=%q err=%v", preview.String(), err)
	}
	if planner.id != "selected" || planner.env != "first:second" {
		t.Fatalf("id=%q env=%q", planner.id, planner.env)
	}
}
