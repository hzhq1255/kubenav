package interaction

import (
	"context"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

func Cancelled(err error) bool {
	switch errs.Primary(err) {
	case ErrCancelled, context.Canceled:
		return true
	}
	return false
}

// PublicError 保留原始链；外层明确选定的诊断优先于下游原因。
func PublicError(err error, fallback string) error {
	if err == nil {
		return nil
	}
	if selected := errs.PrimaryDiagnostic(err); selected != nil {
		return selected
	}
	err = domainDiagnostic(err)
	if len(errs.Diagnostics(err)) != 0 {
		return err
	}
	err = NamespaceError(err)
	if len(errs.Diagnostics(err)) != 0 {
		return err
	}
	reason := errs.Primary(err)
	switch reason {
	case ErrCancelled, ErrProbeTargets, probe.ErrConfigChanged, model.ErrEmptyName:
		return errs.Wrap(err, reason.Error())
	}
	for _, known := range []func(error) error{
		kube.ConfigError, activation.KnownError, environment.KnownError, importing.KnownError, backup.KnownError,
	} {
		if matched := known(reason); matched != nil {
			return errs.Wrap(err, matched.Error())
		}
	}
	return errs.Wrap(err, fallback)
}

// MessageKey 用于模板中由用例选择的固定原因，普通参数（如名称）不翻译。
type MessageKey = errs.MessageKey

func DiagnosticText(lang locale.Language, d errs.Diagnostic) string {
	args := d.Args()
	for i, arg := range args {
		if key, ok := arg.(MessageKey); ok {
			args[i] = lang.Text(string(key))
		}
	}
	var text string
	if len(args) == 0 {
		text = lang.Text(d.Template())
	} else {
		text = lang.Format(d.Template(), args...)
	}
	if d.Target() != "" {
		return d.Target() + ": " + text
	}
	return text
}

func ErrorText(lang locale.Language, err error, fallback string) string {
	var lines []string
	for _, d := range errs.Diagnostics(PublicError(err, fallback)) {
		lines = append(lines, DiagnosticText(lang, d))
	}
	return strings.Join(lines, "\n")
}
