package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/hzhq1255/kubenav/internal/terminal/render"
)

type tuiOutcome struct {
	notice      tuiNote
	doc         tuiDocument
	focus       []string
	reload      bool
	clearChecks bool
}

func (u *terminalUI) setBusy(text string) {
	u.busyNotice = tuiNote{text, uiPlain}
	u.renderKeys()
}

func (u *terminalUI) showCancelled() {
	u.notice = tuiNote{}
	u.cancelled = true
	u.renderKeys()
}

func (u *terminalUI) clearNotice() {
	u.notice = tuiNote{}
	u.cancelled = false
}

func (u *terminalUI) runTask(title string, operation func() (tuiOutcome, error)) {
	u.busy = true
	u.clearNotice()
	u.setBusy(tuiCopy(u.backend.lang, "Reading…", "正在读取…"))
	go func() {
		result, err := operation()
		u.screen.QueueUpdateDraw(func() {
			u.busy = false
			if u.terminalErr != nil {
				// 等读取任务释放连接后再退出，避免后台任务继续等待事件循环。
				u.screen.Stop()
				return
			}
			if errors.Is(err, errCancelled) || errors.Is(err, context.Canceled) {
				u.showCancelled()
				return
			}
			lang := u.backend.lang
			if err != nil {
				msg := lang.Localize(err).Error()
				result.doc = append(tuiDocument{{title: tuiCopy(lang, "Could not complete "+strings.ToLower(title), "操作未完成："+lang.Text(title)),
					titleRole: uiFailure, notes: []tuiNote{{msg, uiFailure}}}}, result.doc...)
			}
			if result.clearChecks {
				clear(u.checked)
			}
			if result.reload && u.reload(result.focus) != nil {
				if result.clearChecks {
					u.renderRows(nil)
				}
				// 目录刷新是独立的读取步骤，失败不能误报为操作失败或暴露下游路径。
				msg := tuiCopy(lang, "Could not reload the library. The list may be out of date.", "无法重新读取配置库，列表可能已过时。")
				result.doc = append(tuiDocument{{notes: []tuiNote{{msg, uiFailure}}}}, result.doc...)
			}
			u.notice = result.notice
			u.renderKeys()
			if len(result.doc) == 0 && render.Width(display(result.notice.text)) > u.width-2 {
				result.doc = tuiDocument{{notes: []tuiNote{result.notice}}}
			}
			if len(result.doc) > 0 {
				u.message(title, result.doc)
			}
		})
	}()
}

func (u *terminalUI) writing() {
	u.screen.QueueUpdateDraw(func() { u.setBusy(tuiCopy(u.backend.lang, "Writing changes…", "正在写入变更…")) })
}

// 用例决定取消是否早于提交，不覆盖已经完成的结果。
func (u *terminalUI) cancellable(message string, operation func(context.Context) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u.screen.QueueUpdateDraw(func() {
		u.cancelBusy = cancel
		u.setBusy(message)
	})
	err := operation(ctx)
	u.screen.QueueUpdateDraw(func() {
		u.cancelBusy = nil
		u.setBusy(tuiCopy(u.backend.lang, "Reading…", "正在读取…"))
	})
	return err
}
