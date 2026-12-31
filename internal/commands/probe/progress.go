package probe

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/hzhq1255/kubenav/internal/probe"
)

// Batch 按目录顺序逐项调用。只在开始下一项前刷新，保留系统的 SIGINT
// 处理和已经提交的历史；返回次数不代表探测或保存成功。
type batchProgress struct {
	probe.EntryProber
	targets []model.Entry
	msg     output.Operation
	done    int
}

func (p *batchProgress) ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error) {
	if width := p.msg.ProgressWidth(); width > 1 {
		// Operation 记录首个写错或短写；进度故障不改变探测结果。
		_ = p.msg.Progress(p.line(width - 1))
	}
	result, err := p.EntryProber.ProbeEntry(ctx, id, timeout)
	p.done++
	return result, err
}

func (p *batchProgress) line(width int) string {
	total := len(p.targets)
	count := fmt.Sprintf("%d/%d", p.done, total)
	hint := "  " + p.msg.Lang.Text("Ctrl-C Interrupt")
	if render.Width(count+hint)+6 > width {
		hint = "  Ctrl-C"
	}
	if render.Width(count+hint) >= width {
		if render.Width(count+" ^C") <= width {
			return count + " ^C"
		}
		return render.Clip(count, width, false, "…")
	}
	if width >= 60 {
		n := 10 * p.done / total
		count += "  " + strings.Repeat("━", n) + strings.Repeat("─", 10-n)
	}
	name := presentation.Display(p.targets[p.done].Name)
	return render.Clip(count+"  "+name, width-render.Width(hint), false, "…") + hint
}

func (p *batchProgress) clear() {
	if p.done > 0 && p.msg.ProgressWidth() > 1 {
		_ = p.msg.Progress("")
	}
}
