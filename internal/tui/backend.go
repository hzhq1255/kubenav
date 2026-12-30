package tui

import (
	"context"
	"errors"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func (u *terminalUI) readSource(ctx context.Context, kind importing.SourceKind, read func(context.Context, importing.Importer) error) error {
	importer := u.backend.Importer
	if kind == importing.SSHHost && u.backend.CanAuthenticateSSH() {
		var stop context.CancelFunc
		ctx, stop = interaction.SSHContext(ctx)
		defer stop()
		importer = importer.WithSSHHandoff(u.authenticateSSH)
	}
	return read(ctx, importer)
}

func (u *terminalUI) authenticateSSH(ctx context.Context, connect func(int) error) error {
	var err error
	u.screen.QueueUpdate(func() {
		if err = ctx.Err(); err != nil {
			return
		}
		if u.restoreTerminal == nil {
			err = errs.New("cannot save terminal state for SSH authentication")
			return
		}
		// tview.Application.Suspend 不返回 Resume 的错误，必须在事件循环里分别检查。
		s := u.activeScreen
		if s == nil {
			err = errs.New("cannot suspend terminal for SSH authentication")
			return
		}
		if err = s.Suspend(); err != nil {
			err = errs.Wrap(err, "cannot suspend terminal for SSH authentication")
			return
		}
		// 暂停成功不保证底层终端已恢复。失败时不能输入密码，也不能把异常状态保存为下一次退出的基准。
		if restoreErr := u.restoreTerminal(); restoreErr != nil {
			u.terminalErr = errs.Wrap(restoreErr, "cannot restore terminal before SSH authentication")
			err = u.terminalErr
			return
		}
		if err = ctx.Err(); err == nil {
			err = connect(u.ttyFD)
		}
		restoreErr := u.restoreTerminal()
		if restoreErr == nil {
			restoreErr = s.Resume()
		}
		if restoreErr != nil {
			u.terminalErr = errs.Wrap(errors.Join(restoreErr, err), "cannot restore terminal after SSH authentication")
			err = u.terminalErr
		}
	})
	return err
}

type Environment interface {
	Current(string) (activation.Current, error)
	DefaultID() string
	PrepareSwitch(activation.SwitchTarget) (bool, error)
	SwitchDefault(activation.SwitchTarget) (activation.SwitchResult, error)
	OverridesDefault(env, target string, relative kube.RelativeReferences) bool
	PlanRemoval(id, env string) (activation.RemovalPlan, error)
}

type Backend struct {
	Environment        Environment
	Directory          environment.Directory
	Importer           importing.Importer
	Repairer           importing.Repairer
	Observation        probe.EntryProber
	Transfer           backup.Transfer
	Runtime            interface{ Scope() (string, error) }
	Lang               locale.Language
	Local              bool
	CanAuthenticateSSH func() bool
}
