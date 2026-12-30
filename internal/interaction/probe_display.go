package interaction

import (
	"errors"
	"strconv"
	"strings"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type ProbeRow struct {
	Name, ID string
	Result   kube.Result
	Err      error
}

func NewProbeRow(lang locale.Language, name, id string, result kube.Result, err error) ProbeRow {
	// 只展示固定诊断，不把存储错误中的路径或下游正文交给任何渲染器。
	if err != nil {
		switch {
		case errors.Is(err, probe.ErrConfigChanged):
			err = errors.New(lang.Text(probe.ErrConfigChanged.Error()))
		case errors.Is(err, activation.ErrSourceChanged):
			err = errors.New(lang.Text(activation.ErrSourceChanged.Error()))
		default:
			message := "cannot probe this target"
			if result.Status != "" {
				message = "could not save probe history"
			}
			err = errors.New(lang.Text(message))
		}
	}
	return ProbeRow{Name: name, ID: id, Result: result, Err: err}
}

func ProbeReviewText(attempts []kube.ReviewAttempt, dumb bool) string {
	parts := make([]string, 0, len(attempts))
	delimiter, blank := " → ", "—"
	if dumb {
		delimiter, blank = " -> ", "-"
	}
	for _, attempt := range attempts {
		status := blank
		if attempt.HTTPStatus != 0 {
			status = strconv.Itoa(attempt.HTTPStatus)
		}
		parts = append(parts, attempt.Version+":"+status)
	}
	return strings.Join(parts, delimiter)
}
