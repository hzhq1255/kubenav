package probe_test

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	probecmd "github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type failedProbeCatalog struct{}

func (failedProbeCatalog) Entries() ([]model.Entry, error) {
	return nil, errors.New("private-entries")
}

func (failedProbeCatalog) Catalog() ([]environment.Item, error) {
	return nil, errors.New("private-catalog")
}

func TestCLIProbeTargetReadDiagnostics(t *testing.T) {
	for _, args := range [][]string{{"Alpha"}, {"--all"}, {"--all", "-o", "json"}} {
		cmd := probecmd.New(probecmd.Options{Directory: failedProbeCatalog{}, Output: output.New(nil, nil, locale.English)})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)
		if err := cmd.Execute(); !errors.Is(err, interaction.ErrProbeTargets) || err.Error() != "cannot read probe targets" {
			t.Fatalf("目标读取未返回安全诊断：%v", args)
		}
	}
}
