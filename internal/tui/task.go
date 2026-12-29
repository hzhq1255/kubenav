package tui

import (
	"context"
	"errors"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

// 只有事件循环绘制弹窗；后台任务等待结果时不持有库锁。
func interact[T any](u *terminalUI, show func(func(T, error))) (T, error) {
	return interactContext(context.Background(), u, show)
}

func interactContext[T any](ctx context.Context, u *terminalUI, show func(func(T, error))) (T, error) {
	type reply struct {
		value T
		err   error
	}
	answer := make(chan reply, 1)
	// 仅事件循环读写 pending。取消与按键同时到达时，已提交的答复不会重复关窗。
	pending := false
	u.screen.QueueUpdateDraw(func() {
		if ctx.Err() != nil {
			return
		}
		pending = true
		show(func(value T, err error) {
			pending = false
			answer <- reply{value, err}
		})
	})
	select {
	case result := <-answer:
		return result.value, result.err
	case <-ctx.Done():
		u.screen.QueueUpdateDraw(func() {
			if pending {
				u.closeDialog()
			}
		})
		var zero T
		return zero, ctx.Err()
	}
}

func (u *terminalUI) ask(title, prompt string) (string, error) {
	return interact(u, func(done func(string, error)) { u.input(title, prompt, "", done) })
}

func (u *terminalUI) askRaw(title, prompt string) (string, error) {
	return interact(u, func(done func(string, error)) { u.inputRaw(title, prompt, "", done) })
}

func (u *terminalUI) confirm(title string, doc tuiDocument, question, action, risk string) error {
	accepted, err := interact(u, func(done func(bool, error)) {
		u.confirmDialog(title, doc, question, action, risk, done)
	})
	if !accepted && err == nil {
		return interaction.ErrCancelled
	}
	return err
}

func (u *terminalUI) editMetadata(context string, metadata *model.Metadata, values interaction.Suggestions) error {
	edited, err := interact(u, func(done func(model.Metadata, error)) {
		// 读取已结束；等待用户编辑时保留任务互斥，只清除进度提示。
		u.setBusy("")
		u.metadataDialog(context, *metadata, values, done)
	})
	if err == nil {
		*metadata = edited
	}
	return err
}

type tuiOutcome struct {
	notice      presentation.Note
	doc         tuiDocument
	focus       []string
	reload      bool
	clearChecks bool
}

func (u *terminalUI) setBusy(text string) {
	u.busyNotice = presentation.Note{Text: text, Role: presentation.Plain}
	u.renderKeys()
}

func (u *terminalUI) showCancelled() {
	u.notice = presentation.Note{}
	u.cancelled = true
	u.renderKeys()
}

func (u *terminalUI) clearNotice() {
	u.notice = presentation.Note{}
	u.cancelled = false
}

func (u *terminalUI) reloadFailure() tuiSection {
	msg := presentation.Bilingual(u.backend.Lang, "Could not reload the library. The list may be out of date.", "无法重新读取配置库，列表可能已过时。")
	return tuiSection{notes: []presentation.Note{{Text: msg, Role: presentation.Failure}}}
}

func (u *terminalUI) runTask(title string, operation func() (tuiOutcome, error)) {
	u.busy = true
	u.clearNotice()
	u.setBusy(presentation.Bilingual(u.backend.Lang, "Reading…", "正在读取…"))
	go func() {
		result, err := operation()
		u.screen.QueueUpdateDraw(func() {
			u.busy = false
			if u.terminalErr != nil {
				// 等读取任务释放连接后再退出，避免后台任务继续等待事件循环。
				u.screen.Stop()
				return
			}
			if errors.Is(err, interaction.ErrCancelled) || errors.Is(err, context.Canceled) {
				u.showCancelled()
				return
			}
			lang := u.backend.Lang
			if err != nil {
				msg := lang.Localize(err).Error()
				result.doc = append(tuiDocument{{title: presentation.Bilingual(lang, "Could not complete "+strings.ToLower(title), "操作未完成："+lang.Text(title)),
					titleRole: presentation.Failure, notes: []presentation.Note{{Text: msg, Role: presentation.Failure}}}}, result.doc...)
			}
			if result.clearChecks {
				clear(u.checked)
			}
			if result.reload && u.reload(result.focus) != nil {
				if result.clearChecks {
					u.renderRows(nil)
				}
				// 目录刷新是独立的读取步骤，失败不能误报为操作失败或暴露下游路径。
				failure := u.reloadFailure()
				if result.notice.Text != "" {
					// 短屏弹窗会遮住页脚，操作结果也要能在弹窗里滚动查看。
					failure.notes = append(failure.notes, result.notice)
					result.notice = presentation.Note{}
				}
				result.doc = append(tuiDocument{failure}, result.doc...)
			}
			u.notice = result.notice
			u.renderKeys()
			if len(result.doc) == 0 && render.Width(presentation.Display(result.notice.Text)) > u.width-2 {
				result.doc = tuiDocument{{notes: []presentation.Note{result.notice}}}
			}
			if len(result.doc) > 0 {
				u.message(title, result.doc)
			}
		})
	}()
}

func (u *terminalUI) writing() {
	u.screen.QueueUpdateDraw(func() {
		u.setBusy(presentation.Bilingual(u.backend.Lang, "Writing changes…", "正在写入变更…"))
	})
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
		u.setBusy(presentation.Bilingual(u.backend.Lang, "Reading…", "正在读取…"))
	})
	return err
}
