package integration_test

import (
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/wiring"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestSSHStoredPathLiteralAndCleanAlias(t *testing.T) {
	env := commandtest.LinkedSandbox(t)
	commandtest.MockPathSSH(t, env)
	clitest.Put(t, "remote/~/marker", "")
	clitest.Put(t, "remote/config", commandtest.Config("https://literal.invalid", "literal"))
	clitest.Put(t, "config", commandtest.Config("https://wrong.invalid", "wrong"))
	clitest.Put(t, "shared/config", commandtest.Config("https://old.invalid", "old"))
	t.Chdir("remote")
	load := func(path string) {
		t.Helper()
		invoke(t, "y\n", "import", "--refresh", "--no-edit", "--ssh", "mock", "--remote-path", path)
	}
	load("~/~/../config")
	first := commandtest.Entries(t, env.Store)[0]
	plan, problems, err := wiring.Bind(env.Home, env.Store).Importer.PlanRefresh(t.Context(), first.ID)
	if first.Source.Path != "~/../config" || err != nil || len(problems) != 0 || plan.Items()[0].Server != "https://literal.invalid" {
		t.Error("stored path expanded a literal tilde during refresh")
	}
	load("../shared/config")
	before := commandtest.Entries(t, env.Store)
	clitest.Put(t, "../shared/config", commandtest.Config("https://changed.invalid", "changed"))
	load(".././shared//config")
	after := commandtest.Entries(t, env.Store)
	if len(before) != 2 || len(after) != 2 {
		t.Fatal("redundant path components created a duplicate source")
	}
	for _, old := range before {
		if old.ID != first.ID && !slices.ContainsFunc(after, func(e model.Entry) bool {
			return e.ID == old.ID && e.Source.Path == "../shared/config" && e.Digest != old.Digest
		}) {
			t.Fatal("old SSH locator was not refreshed in place")
		}
	}
}

func TestSSHAbsoluteRootParentMatchesOldSource(t *testing.T) {
	env := commandtest.LinkedSandbox(t)
	commandtest.MockPathSSH(t, env)
	load := func(path string) {
		t.Helper()
		invoke(t, "y\n", "import", "--refresh", "--no-edit", "--ssh", "mock", "--remote-path", path)
	}
	clitest.Put(t, "config", commandtest.Config("https://old.invalid", "old"))
	load(env.Home + "/config")
	old := commandtest.Entries(t, env.Store)[0]
	clitest.Put(t, "config", commandtest.Config("https://changed.invalid", "changed"))
	load("/.././/.." + env.Home + "/config")
	if got := commandtest.Entries(t, env.Store); len(got) != 1 || got[0].ID != old.ID || got[0].Source != old.Source || got[0].Digest == old.Digest {
		t.Fatal("absolute root parents did not refresh the old SSH source")
	}
}
