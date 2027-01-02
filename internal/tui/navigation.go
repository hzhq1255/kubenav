package tui

import (
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func (u *terminalUI) renderKeys() {
	lang := u.backend.Lang
	width := max(u.frameWidth, 1)
	note := u.notice
	// 结果可能含完整文件路径。沿用终端实际宽度，避免限宽后多出确认弹窗。
	if note.Text != "" && !u.busy && render.Width(presentation.Display(note.Text)) > width {
		width = max(width, u.width-2)
	}
	left := max(0, (u.width-width)/2)
	u.keys.SetBorderPadding(0, 0, left, max(0, u.width-width-left))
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
		text = lang.Text("Stale list: Enter Reload  q Quit")
		note.Role = presentation.Warning
	case note.Text != "":
		text = note.Text
	case u.cancelled:
		text = lang.Text("Cancelled.")
		const gap = "  ·  "
		room := width - render.Width(text+gap)
		keys := u.navigationKeys(room)
		if room < presentation.Narrow && u.keyRows == 2 {
			u.keys.SetText(u.theme.paint(text, presentation.Plain) + "\n" + u.theme.shortcut(u.navigationKeys(width)))
			return
		}
		if room < 26 {
			keys = lang.Text("? Help") + "  " + lang.Text("q Quit")
		}
		u.keys.SetText(u.theme.paint(text+gap, presentation.Plain) + u.theme.shortcut(keys))
		return
	default:
		text = u.navigationKeys(width)
		if u.keyRows == 2 {
			u.keys.SetText(u.theme.tone(presentation.Muted, strings.Repeat("─", width)) + "\n" + u.theme.shortcut(text))
		} else {
			u.keys.SetText(u.theme.shortcut(text))
		}
		return
	}
	u.keys.SetText(u.theme.paint(render.Clip(presentation.Display(text), width, false, "…"), note.Role))
}

func (u *terminalUI) navigationKeys(width int) string {
	lang := u.backend.Lang
	tr := lang.Text
	var keys []string
	if u.sideVisible && u.sidebar.HasFocus() {
		keys = []string{lang.Text("Enter Open"), lang.Text("Tab Catalog"), tr("? Help")}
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
			if !u.cancelled || width >= presentation.Narrow {
				if item.ConfigProblem != nil {
					keys = append(keys, tr("F Repair"))
				} else if u.switchScope != tr("u: blocked") {
					keys = append(keys, tr("u Switch"))
				}
			}
			primary := []string{tr("Enter Details"), tr("/ Search"), tr("? Help"), tr("q Quit")}
			if render.Width(strings.Join(append(keys, primary...), "  ")) > width {
				primary = []string{tr("? Help"), tr("q Quit"), tr("Enter Details"), tr("/ Search")}
			}
			keys = append(keys, primary...)
			optional = append(optional, tr("Space Check"))
		default:
			keys = append(keys, tr("/ Search"), lang.Text("a Import"), tr("? Help"))
		}
		if visible && item.ConfigProblem != nil && !slices.Contains(keys, tr("F Repair")) {
			optional = append(optional, tr("F Repair"))
		}
		if !slices.Contains(keys, tr("q Quit")) {
			optional = append(optional, tr("q Quit"))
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
		if len(u.rows) > 0 {
			optional = append(optional, tr("P Probe all"))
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
	if u.belowMinimum() {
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
			u.setBusy(u.backend.Lang.Text("Cancelling request…"))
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
	changed := u.syncDefault()
	if changed && u.table.HasFocus() && !u.backend.Local && event.Key() == tcell.KeyRune && event.Rune() == 'u' {
		u.notice = presentation.Note{Text: u.backend.Lang.Text("Default changed. Check before u."), Role: presentation.Warning}
		u.renderKeys()
		return nil
	}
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
		for _, action := range u.sideAction {
			if action.key == event.Rune() {
				action.run()
				return nil
			}
		}
		switch event.Rune() {
		case '/':
			u.setFilter("Search names, groups and tags", &u.query)
		case 'g':
			u.setFilter("Filter by exact group", &u.group)
		case 's':
			u.selectProbeStatus()
		case 'x':
			u.query, u.group, u.probeStatus = "", "", ""
			u.renderRows(nil)
		case 'P':
			u.probeCatalog()
		default:
			if !u.table.HasFocus() || !u.catalogKey(event.Rune()) {
				return event
			}
		}
	default:
		return event
	}
	return nil
}

// catalogKey 只由目录焦点分派，新增条目操作默认不会穿透侧栏。
func (u *terminalUI) catalogKey(key rune) bool {
	switch key {
	case 'F':
		u.repairSelected()
	case 'e':
		u.editSelected()
	case ' ':
		u.toggleChecked()
	case 'E':
		u.editChecked()
	case 'X':
		if len(u.checked) > 0 {
			clear(u.checked)
			u.renderRows(nil)
		}
	case 'u':
		u.switchSelected()
	case 'p':
		u.probeSelected()
	case 'd':
		u.removeSelected()
	default:
		return false
	}
	return true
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
	statuses := append([]string{""}, interaction.ProbeStatuses()...)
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
		defaultID := u.backend.Environment.DefaultID()
		u.screen.QueueUpdateDraw(func() {
			u.globalID = defaultID
			for i := range u.rows {
				if u.rows[i].ID == item.ID {
					u.rows[i] = item
					break
				}
			}
			u.renderRows([]string{item.ID})
			if current, ok := u.selected(); !ok || current.ID != item.ID {
				err = errs.New("switch target changed; select it again")
			}
		})
		if err != nil {
			return tuiOutcome{}, err
		}
		return tuiOutcome{doc: u.detailDocument(item.Name, interaction.EntrySections(), u.entryFields(item))}, nil
	})
}

func (u *terminalUI) showHelp() {
	u.message("Keyboard shortcuts", u.help())
}

func (u *terminalUI) help() tuiDocument {
	l := u.backend.Lang
	navigation := []interaction.DetailField{
		interaction.Field("Enter", l.Text("Open details or activate the selected action")),
		interaction.Field("↑↓ / PgUp/PgDn", l.Text("Move or scroll")),
	}
	if u.sideVisible {
		navigation = append(navigation, interaction.Field("Tab / ← →", l.Text("Move between actions and catalog (wide screens)")))
	}
	doc := tuiDocument{
		{title: l.TextContext(i18n.Heading, "Navigation"), fields: navigation},
		{title: l.Text("Search and filters"), fields: []interaction.DetailField{
			interaction.Field("/", l.Text("Search names, groups and tags")),
			interaction.Field("g / s / x", l.Text("Filter group / filter probe status / clear filters")),
		}},
		{title: l.TextContext(i18n.Heading, "Entries"), fields: []interaction.DetailField{
			interaction.Field("c", l.Text("Current context")),
			interaction.Field("e / u / d", l.Text("Edit / switch session or default / delete")),
			interaction.Field("p / P", l.Text("Probe selected / probe all")),
			interaction.Field("R", l.Text("Refresh source")),
			interaction.Field("F", l.Text("Repair damaged entry")),
		}, notes: []presentation.Note{{Text: l.Text("* = global default")}, {Text: l.Text("Probe results are historical.")}}},
		{title: l.Text("Batch selection"), fields: []interaction.DetailField{
			interaction.Field("Space", l.Text("Check or uncheck the focused entry")),
			interaction.Field("E", l.Text("Batch edit checked entries, including entries hidden by filters")),
			interaction.Field("X", l.Text("Clear checks without clearing filters")),
		}},
		{title: l.Text("Library"), fields: []interaction.DetailField{
			interaction.Field("a / b / r", l.Text("Import / backup / restore")),
		}},
		{title: l.TextContext(i18n.Heading, "Close and quit"), fields: []interaction.DetailField{
			interaction.Field("?", l.Text("Help")),
			interaction.Field("Esc / Ctrl-C", l.Text("Close, cancel or quit")),
			interaction.Field("q", l.Text("Quit")),
		}},
	}
	for i := range doc {
		doc[i].number = i + 1
		doc[i].shortcuts = true
	}
	return doc
}
