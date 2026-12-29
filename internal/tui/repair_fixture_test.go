package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const (
	repairTestName   = "研发e\u0301[red]"
	repairTestBroken = "token: synthetic-original-secret\ncontexts: [\n"
	repairTestToken  = "synthetic-new-secret"
)

func repairCLIFixture(t *testing.T) (sandbox, model.Entry, string) {
	t.Helper()
	env := isolate(t)
	source := filepath.Join(env.home, "original.yaml")
	put(t, source, config("https://original.example.invalid", "synthetic-old"))
	invoke(t, "y\n", "import", "--no-edit", "--name", repairTestName, "--group", "lab", "--tags", "green", source)
	invoke(t, "", "use", repairTestName)
	entry := entries(t, env.store)[0]
	entry.Probe = model.Probe{Time: time.Unix(20, 0).UTC(), Status: "available", Version: "v1.36.0"}
	if err := env.store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry}})
	}); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(env.home, "替换 config.yaml")
	put(t, candidate, config("https://replacement.example.invalid:6443", repairTestToken))
	put(t, env.store.Path(entry.ID), repairTestBroken)
	return env, entry, candidate
}

func assertRepairTestFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("unexpected file contents: %v", err)
	}
}

func assertRepairTestNoRescue(t *testing.T, root string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, "backups", "repair-*.yaml"))
	if err != nil || len(matches) > 0 {
		t.Fatalf("repair created a rescue copy before confirmation: %v", err)
	}
}

type repairerFunc func(context.Context, string, string) (importing.RepairPlan, error)

func (f repairerFunc) PlanRepair(ctx context.Context, id, path string) (importing.RepairPlan, error) {
	return f(ctx, id, path)
}
