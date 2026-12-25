package terminal

import (
	"strings"

	"github.com/hzhq1255/kubenav/internal/terminal/protocol"
)

type probeDiagnostics []string

func (d probeDiagnostics) Error() string { return strings.Join(d, "\n") }

// 一个目标未能读取时不虚构结果。历史保存失败不改变已经取得的探测结论。
func (a app) writeMachineProbes(rows []probeRow, format protocol.Format) error {
	items := make([]protocol.ProbeResult, 0, len(rows))
	var failures probeDiagnostics
	for _, row := range rows {
		failure := row.err
		if row.result.Status != "" {
			items = append(items, protocol.Probe(row.name, row.id, row.result))
			if failure == nil {
				failure = a.probeResultError(row.result)
			}
		}
		if failure != nil {
			message := failure.Error()
			if row.id != "" {
				message = row.id + ": " + message
			}
			failures = append(failures, message)
		}
	}
	if len(items) != 0 {
		if err := protocol.Write(a.out, items, format); err != nil {
			return err
		}
	}
	if len(failures) != 0 {
		return failures
	}
	return nil
}
