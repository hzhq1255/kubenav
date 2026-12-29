package probe_test

import (
	"errors"
	"testing"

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
		cmd := probecmd.New(probecmd.Options{Directory: failedProbeCatalog{}, Lang: locale.English})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != interaction.ErrProbeTargets {
			t.Fatalf("目标读取未返回安全诊断：%v", args)
		}
	}
}
