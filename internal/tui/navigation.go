package tui

import (
	"errors"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (u *terminalUI) renderKeys() {
	lang := u.backend.Lang
	width := max(u.width-2, 1)
	note := u.notice
	var text string
	switch {
	case u.dialogKey != nil:
		// 弹窗有自己的操作提示；只有已完成的结果可以与弹窗同时展示。
		if !u.busy {
			text = note.Text
		}
	case u.busy:
		note = u.busyNotice
		text = note.Text
		if u.cancelBusy != nil {
			hint := lang.Text("  Esc Cancel operation")
			text = render.Clip(presentation.Display(text), max(1, width-render.Width(hint)), false, "…") + hint
		}
	case u.catalogStale:
		text = presentation.Bilingual(lang, "Stale list: Enter Reload  q Quit", "目录已过时：Enter 重读  q 退出")
		note.Role = presentation.Warning
	case note.Text != "":
		text = note.Text
	case u.cancelled:
		text = presentation.Bilingual(lang, "Cancelled.", "已取消。")
		const gap = "  ·  "
		if keys := u.navigationKeys(width - render.Width(text+gap)); keys != "" {
			text += gap + keys
		}
	default:
		text = u.navigationKeys(width)
	}
	u.keys.SetText(u.theme.paint(render.Clip(presentation.Display(text), width, false, "…"), note.Role))
}

func (u *terminalUI) navigationKeys(width int) string {
	lang := u.backend.Lang
	tr := lang.Text
	var keys []string
	if u.sideVisible && u.sidebar.HasFocus() {
		keys = []string{presentation.Bilingual(lang, "Enter Open", "Enter 打开"), presentation.Bilingual(lang, "Tab Catalog", "Tab 目录"), tr("? Help")}
	} else {
		item, visible := u.selected()
		var optional []string
		switch {
		case len(u.checked) > 0:
			if visible {
				keys = append(keys, tr("Space Toggle"))
			}
			keys = append(keys, tr("E Batch edit"), tr("? Help"))
			optional = append(optional, tr("X Clear checks"))
			if visible {
				optional = append(optional, tr("Enter Details"))
			}
		case visible:
			keys = append(keys, tr("Enter Details"), tr("Space Check"), tr("? Help"))
			withSearch := []string{tr("Enter Details"), tr("/ Search"), tr("? Help"), tr("Space Check")}
			if render.Width(strings.Join(withSearch, "  ")) <= width {
				keys = withSearch
			}
		default:
			keys = append(keys, tr("/ Search"), presentation.Bilingual(lang, "a Import", "a 导入"), tr("? Help"))
		}
		if visible && item.ConfigProblem != nil {
			optional = append(optional, tr("F Repair"))
		}
		if u.query != "" || u.group != "" || u.probeStatus != "" {
			optional = append(optional, tr("x Clear filters"))
		}
		if u.sideVisible {
			optional = append(optional, tr("Tab Actions"))
		}
		if len(u.checked) > 0 {
			optional = append(optional, tr("/ Search"))
		}
		keys = append(keys, optional...)
	}
	var text string
	for _, key := range keys {
		next := key
		if text != "" {
			next = text + "  " + key
		}
		if render.Width(next) <= width {
			text = next
		}
	}
	return text
}

func (u *terminalUI) key(event *tcell.EventKey) *tcell.EventKey {
	if u.tooSmall {
		switch {
		case event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC:
		case !u.busy && u.dialogKey == nil && event.Key() == tcell.KeyRune && event.Rune() == 'q':
		default:
			return nil
		}
	}
	if u.dialogKey != nil {
		if event.Key() == tcell.KeyCtrlC {
			event = tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)
		}
		return u.dialogKey(event)
	}
	if u.busy {
		if u.cancelBusy != nil && (event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC) {
			u.cancelBusy()
			u.cancelBusy = nil
			u.setBusy(presentation.Bilingual(u.backend.Lang, "Cancelling request…", "正在取消请求…"))
		}
		return nil
	}
	if u.catalogStale {
		// 只重读目录，不能把这次按键继续交给原来的表格或侧栏操作。
		switch {
		case event.Key() == tcell.KeyEnter:
			u.clearNotice()
			if u.reload(u.reloadFocus) != nil {
				u.message("Catalog", tuiDocument{u.reloadFailure()})
			}
			u.renderKeys()
		case event.Key() == tcell.KeyEscape || event.Key() == tcell.KeyCtrlC || (event.Key() == tcell.KeyRune && event.Rune() == 'q'):
			u.screen.Stop()
		}
		return nil
	}
	if !u.sideVisible && u.sidebar.HasFocus() {
		u.focus(u.table)
	}
	u.clearNotice()
	u.renderKeys()
	switch event.Key() {
	case tcell.KeyTab, tcell.KeyBacktab:
		switch {
		case u.sidebar.HasFocus():
			u.focus(u.table)
		case u.sideVisible:
			u.focus(u.sidebar)
		}
	case tcell.KeyLeft:
		if u.sideVisible {
			u.focus(u.sidebar)
		}
	case tcell.KeyRight:
		u.focus(u.table)
	case tcell.KeyEscape, tcell.KeyCtrlC:
		u.screen.Stop()
	case tcell.KeyRune:
		switch event.Rune() {
		case 'q':
			u.screen.Stop()
		case '?':
			u.help()
		case '/':
			u.setFilter("Search names, groups and tags", &u.query)
		case 'g':
			u.setFilter("Filter by exact group", &u.group)
		case 's':
			u.selectProbeStatus()
		case 'x':
			u.query, u.group, u.probeStatus = "", "", ""
			u.renderRows(nil)
		case 'a':
			u.importSources()
		case 'R':
			u.refreshSource()
		case 'F':
			u.repairSelected()
		case 'c':
			u.currentContext()
		case 'b':
			u.backup()
		case 'r':
			u.restore()
		case 'e':
			u.editSelected()
		case ' ':
			if u.table.HasFocus() {
				u.toggleChecked()
			}
		case 'E':
			if u.table.HasFocus() {
				u.editChecked()
			}
		case 'X':
			if u.table.HasFocus() && len(u.checked) > 0 {
				clear(u.checked)
				u.renderRows(nil)
			}
		case 'u':
			u.switchSelected()
		case 'p':
			u.probeSelected()
		case 'P':
			u.probeCatalog()
		case 'd':
			u.removeSelected()
		default:
			return event
		}
	default:
		return event
	}
	return nil
}

func (u *terminalUI) setFilter(label string, value *string) {
	u.input(label, strings.TrimSpace(u.backend.Lang.Text(" (empty clears the filter)")), *value, func(text string, err error) {
		if err == nil {
			*value = text
			u.renderRows(nil)
		} else {
			u.showCancelled()
		}
	})
}

func (u *terminalUI) selectProbeStatus() {
	statuses := append([]string{""}, locale.ProbeStatuses()...)
	labels := []string{u.backend.Lang.Text("All probe statuses")}
	for _, status := range statuses[1:] {
		labels = append(labels, u.backend.Lang.Text(status))
	}
	u.pickDialog("Filter by exact probe status", labels, max(0, slices.Index(statuses, u.probeStatus)), func(index int, err error) {
		if err == nil {
			u.probeStatus = statuses[index]
			u.renderRows(nil)
		} else {
			u.showCancelled()
		}
	})
}

func (u *terminalUI) inspect() {
	selected, ok := u.selected()
	if !ok {
		return
	}
	u.runTask("Context details", func() (tuiOutcome, error) {
		item, err := u.backend.Directory.Item(selected.ID)
		if err != nil {
			return tuiOutcome{reload: true}, err
		}
		// 详情和返回后的目录必须使用同一份快照，不能再读一次覆盖用户看到的目标。
		u.screen.QueueUpdateDraw(func() {
			for i := range u.rows {
				if u.rows[i].ID == item.ID {
					u.rows[i] = item
					break
				}
			}
			u.renderRows([]string{item.ID})
			if current, ok := u.selected(); !ok || current.ID != item.ID {
				err = errors.New("switch target changed; select it again")
			}
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		return tuiOutcome{doc: tuiFields(item.Name, u.entryFields(item)...)}, nil
	})
}

func (u *terminalUI) help() {
	l := u.backend.Lang
	u.message("Keyboard shortcuts", tuiDocument{
		{title: presentation.Bilingual(l, "Navigation", "导航"), fields: []interaction.DetailField{
			interaction.Field("Tab / ← →", presentation.Bilingual(l, "Move between actions and catalog (wide screens)", "在操作栏和目录之间切换（宽屏）")),
			interaction.Field("↑ ↓ / PgUp PgDn", presentation.Bilingual(l, "Move or scroll", "移动或翻页")),
			interaction.Field("Enter", presentation.Bilingual(l, "Open details or activate the selected action", "打开详情或执行所选操作")),
		}},
		{title: presentation.Bilingual(l, "Search and filters", "搜索与筛选"), fields: []interaction.DetailField{
			interaction.Field("/", presentation.Bilingual(l, "Search names, groups and tags", "搜索名称、分组和标签")),
			interaction.Field("g / s / x", presentation.Bilingual(l, "Filter group / filter probe status / clear filters", "筛选分组 / 筛选探测状态 / 清除筛选")),
		}},
		{title: presentation.Bilingual(l, "Entries", "条目"), fields: []interaction.DetailField{
			interaction.Field("c", l.Text("Current context")),
			interaction.Field("e / u / d", presentation.Bilingual(l, "Edit / switch session or default / delete", "编辑 / 切换会话或全局默认 / 删除")),
			interaction.Field("p / P", presentation.Bilingual(l, "Probe selected / probe all", "探测所选条目 / 探测全部")),
			interaction.Field("R", l.Text("Refresh source")),
			interaction.Field("F", l.Text("Repair damaged entry")),
		}, notes: []presentation.Note{{Text: l.Text("* = global default"), Role: presentation.Plain}}},
		{title: l.Text("Batch selection"), fields: []interaction.DetailField{
			interaction.Field("Space", l.Text("Check or uncheck the focused entry")),
			interaction.Field("E", l.Text("Batch edit checked entries, including entries hidden by filters")),
			interaction.Field("X", l.Text("Clear checked entries without clearing filters")),
		}},
		{title: presentation.Bilingual(l, "Library", "配置库"), fields: []interaction.DetailField{
			interaction.Field("a / b / r", presentation.Bilingual(l, "Import / backup / restore", "导入 / 备份 / 恢复")),
		}},
		{title: presentation.Bilingual(l, "Close and quit", "关闭与退出"), fields: []interaction.DetailField{
			interaction.Field("?", l.Text("Help")),
			interaction.Field("Esc / Ctrl-C", presentation.Bilingual(l, "Close, cancel or quit", "关闭、取消或退出")),
			interaction.Field("q", l.Text("Quit")),
		}},
	})
}
