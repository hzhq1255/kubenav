package terminal

import (
	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type tuiEnvironment interface {
	Current(string) (activation.Current, error)
	DefaultID() string
	PrepareSwitch(activation.SwitchTarget) (bool, error)
	SwitchDefault(activation.SwitchTarget) (activation.SwitchResult, error)
	OverridesDefault(env, target string, relative kube.RelativeReferences) bool
	PlanRemoval(id, env string) (activation.RemovalPlan, error)
}

type tuiBackend struct {
	environment        tuiEnvironment
	directory          environment.Directory
	importer           importing.Importer
	repairer           importing.Repairer
	observation        probe.EntryProber
	transfer           backup.Transfer
	runtime            interface{ Scope() (string, error) }
	lang               locale.Language
	local              bool
	canAuthenticateSSH func() bool
}

func (a app) tuiBackend() tuiBackend {
	// 交接时再检查前台进程组，启动时的终端状态可能已经变化。
	in, out := a.stdin, a.out
	return tuiBackend{
		environment: a.environment, directory: a.directory, importer: a.importer,
		repairer: a.repairer, observation: a.observation, transfer: a.transfer,
		runtime: a.runtime, lang: a.lang, local: a.local,
		canAuthenticateSSH: func() bool { return canAuthenticateSSH(in, out) },
	}
}
