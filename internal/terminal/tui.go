package terminal

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/common/render"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/rivo/tview"
	"golang.org/x/term"
)

const (
	tuiMinWidth, tuiMinHeight = 36, 12
	tuiHeaderRows, tuiKeyRows = 2, 1
	tuiMinCatalogTableRows    = 2 // 固定表头与一条实际记录。
)

type terminalUI struct {
	backend         tuiBackend
	theme           tuiTheme
	screen          *tview.Application
	activeScreen    tcell.Screen
	ttyFD           int
	restoreTerminal func() error
	terminalErr     error
	pages           *tview.Pages
	sidebar         *tview.Table
	table           *tview.Table
	sideAction      []tuiAction

	header, filter, details, legend, keys *tview.TextView
	root, body, catalog                   *tview.Flex
	filterRows, legendRows                int
	rows, visible                         []environment.Item
	checked                               map[string]model.Entry
	rowIndex                              map[int]int
	rowFocus, sideFocus                   int
	query, group, probeStatus             string
	globalID                              string
	switchScope                           string
	width, height, innerWidth             int
	sideVisible, tooSmall                 bool

	notice, busyNotice presentation.Note
	cancelled          bool
	busy               bool
	cancelBusy         func()
	dialogKey          func(*tcell.EventKey) *tcell.EventKey
	returnFocus        tview.Primitive
}

func (a app) tui() error {
	hint := presentation.Bilingual(a.lang, "Use kubenav ls to browse entries or kubenav --help for commands.", "可用 kubenav ls 查看条目，或用 kubenav --help 查看命令。")
	// 全屏接管的是进程的终端，不是任意实现了 Fd 的 writer。
	if !a.terminal || !isTerminal(a.out) || os.Getenv("TERM") == "dumb" {
		fmt.Fprintln(a.console.out, hint)
		return errors.New(a.lang.Text("tui requires an interactive terminal"))
	}
	ui, err := newTerminalUI(a.tuiBackend())
	if err != nil {
		return err
	}
	// 必须在 Run 切换到全屏原始模式之前保存控制终端，不能依赖暂停后的状态。
	// 没有可用快照时只禁止认证交接，不影响其他操作。
	if tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
		defer tty.Close()
		fd := int(tty.Fd())
		if state, err := term.GetState(fd); err == nil {
			ui.ttyFD = fd
			ui.restoreTerminal = func() error { return restoreSSHState(fd, state) }
		}
	}
	err = ui.screen.Run()
	if ui.terminalErr != nil && ui.restoreTerminal != nil {
		// 恢复失败后已停止全屏事件循环，退出前再尝试恢复一次。
		_ = ui.restoreTerminal()
		return ui.terminalErr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", hint, err)
	}
	return nil
}

func newTerminalUI(a tuiBackend) (*terminalUI, error) {
	u := &terminalUI{backend: a, theme: tuiTheme{presentation.PlainColors()}, screen: tview.NewApplication().EnablePaste(true),
		pages: tview.NewPages(), checked: make(map[string]model.Entry), rowFocus: -1, sideFocus: -1}
	u.pages.SetBackgroundColor(tcell.ColorDefault)
	u.header, u.filter, u.details, u.legend, u.keys = tuiText(), tuiText(), tuiText(), tuiText(), tuiText()
	u.table = tuiTable().SetFixed(1, 0)
	u.sideAction = []tuiAction{
		{"Catalog", 'l', func() { u.focus(u.table) }},
		{"Import", 'a', u.importSources},
		{"Refresh source", 'R', u.refreshSource},
		{"Current context", 'c', u.currentContext},
		{"Backup", 'b', u.backup},
		{"Restore", 'r', u.restore},
		{"Help", '?', u.help},
		{"Quit", 'q', u.screen.Stop},
	}
	u.sidebar = tuiTable().SetFixed(1, 0)
	u.sidebar.SetCell(0, 0, tuiCell("  "+u.theme.paint(a.lang.Text("Actions"), presentation.Heading)).SetSelectable(false))
	for i := range u.sideAction {
		u.sidebar.SetCell(i+1, 0, tuiCell(u.sideLine(i+1, false)))
	}
	u.sidebar.Select(1, 0)
	u.sidebar.SetSelectionChangedFunc(func(_, _ int) { u.renderFocus() })
	u.sidebar.SetSelectedFunc(func(row, _ int) {
		if row > 0 && row <= len(u.sideAction) {
			u.sideAction[row-1].run()
		}
	})
	u.table.SetSelectionChangedFunc(func(_, _ int) {
		u.renderFocus()
		u.renderDetails()
		u.renderKeys()
	})
	u.table.SetSelectedFunc(func(_, _ int) { u.inspect() })

	u.catalog = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(u.filter, 1, 0, false).
		AddItem(u.table, 0, 1, true).
		AddItem(u.legend, 1, 0, false).
		AddItem(u.details, 2, 0, false)
	u.body = tview.NewFlex().AddItem(u.sidebar, 0, 0, false).AddItem(nil, 0, 0, false).
		AddItem(u.catalog, 0, 1, true)
	u.body.SetBackgroundColor(tcell.ColorDefault)
	u.catalog.SetBackgroundColor(tcell.ColorDefault)
	u.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(u.header, tuiHeaderRows, 0, false).AddItem(u.body, 0, 1, true).AddItem(u.keys, tuiKeyRows, 0, false)
	u.root.SetBackgroundColor(tcell.ColorDefault)
	u.root.SetBorderPadding(0, 0, 1, 1)
	u.pages.AddPage("catalog", u.root, true, true)
	small := tuiText().SetWrap(true).SetWordWrap(true)
	small.SetText(u.theme.paint(presentation.Bilingual(a.lang, "Enlarge the terminal (at least 36 × 12).", "请放大终端（至少 36 列 × 12 行）。"), presentation.Heading))
	u.screen.SetRoot(u.pages, true).SetFocus(u.table).SetInputCapture(u.key)
	u.screen.SetBeforeDrawFunc(func(s tcell.Screen) bool {
		if u.terminalErr != nil {
			return true
		}
		u.activeScreen = s
		width, height := s.Size()
		u.resize(width, height)
		if u.tooSmall {
			// 不替换底下的焦点或弹窗，也不绘制藏在提示后面的控件。
			s.HideCursor()
			small.SetRect(0, 0, width, height)
			small.Draw(s)
			return true
		}
		return false
	})
	return u, u.reload(nil)
}

func (u *terminalUI) resize(width, height int) {
	if width == u.width && height == u.height {
		return
	}
	u.width, u.height = width, height
	u.tooSmall = width < tuiMinWidth || height < tuiMinHeight
	if u.tooSmall {
		return
	}
	u.sideVisible = width >= presentation.Wide
	sideWidth, gap := 0, 0
	if u.sideVisible {
		sideWidth, gap = 20, 2
	} else if u.sidebar.HasFocus() {
		// BeforeDraw 持有 Application 锁，焦点切换必须排到本帧之后。
		go u.screen.QueueUpdateDraw(func() {
			if !u.sideVisible && !u.tooSmall && u.sidebar.HasFocus() {
				u.focus(u.table)
			}
		})
	}
	u.body.ResizeItem(u.sidebar, sideWidth, 0).ResizeItem(nil, gap, 0)
	u.innerWidth = width - sideWidth - gap - 2
	u.renderRows(nil)
}

func (u *terminalUI) focus(p tview.Primitive) {
	u.screen.SetFocus(p)
	u.renderFocus()
	u.renderFilters(max(u.innerWidth, 34))
	u.renderKeys()
}

type tuiAction struct {
	title string
	key   rune
	run   func()
}

func (u *terminalUI) sideLine(row int, focused bool) string {
	action := u.sideAction[row-1]
	return u.theme.cursor(focused) + string(action.key) + "  " +
		u.theme.paint(render.Clip(u.backend.lang.Text(action.title), 15, false, "…"), presentation.Plain)
}

func (u *terminalUI) renderFocus() {
	if row := u.sideFocus; row > 0 {
		u.sidebar.GetCell(row, 0).SetText(u.sideLine(row, false))
	}
	u.sideFocus = -1
	sideRole := presentation.Heading
	if row, _ := u.sidebar.GetSelection(); u.sideVisible && u.sidebar.HasFocus() && row > 0 {
		u.sideFocus = row
		sideRole = presentation.Focus
		u.sidebar.GetCell(row, 0).SetText(u.sideLine(row, true))
	}
	u.sidebar.GetCell(0, 0).SetText("  " + u.theme.paint(u.backend.lang.Text("Actions"), sideRole))
	if u.rowFocus > 0 {
		cell := u.table.GetCell(u.rowFocus, 0)
		cell.SetText(u.theme.cursor(false) + cell.GetReference().(string))
	}
	u.rowFocus = -1
	if row, _ := u.table.GetSelection(); u.table.HasFocus() {
		if _, ok := u.rowIndex[row]; ok {
			u.rowFocus = row
			cell := u.table.GetCell(row, 0)
			cell.SetText(u.theme.cursor(true) + cell.GetReference().(string))
		}
	}
}

func (u *terminalUI) reload(prefer []string) error {
	rows, err := u.backend.directory.Catalog()
	if err != nil {
		return err
	}
	u.rows = rows
	u.globalID = u.backend.environment.DefaultID()
	scope, scopeErr := u.backend.runtime.Scope()
	switch {
	case scopeErr != nil:
		u.switchScope = presentation.Bilingual(u.backend.lang, "u: blocked", "u: 禁止切换")
	case scope == "global":
		u.switchScope = presentation.Bilingual(u.backend.lang, "u: global", "u: 全局")
	default:
		u.switchScope = presentation.Bilingual(u.backend.lang, "u: session", "u: 会话")
	}
	u.renderRows(prefer)
	return nil
}

func (u *terminalUI) selected() (environment.Item, bool) {
	row, _ := u.table.GetSelection()
	if index, ok := u.rowIndex[row]; ok {
		return u.visible[index], true
	}
	return environment.Item{}, false
}

// catalogDisplayNames 只改显示名称：原名重复沿用出现顺序的 [n]，
// 截断冲突使用目录初始位置的 #n；最终再校验，避免不同组加后缀后再次撞名。
func catalogDisplayNames(rows []environment.Item, width int) map[string]string {
	names := make(map[string]string, len(rows))
	if width <= 0 {
		return names
	}
	counts := make(map[string]int, len(rows))
	numbers := make(map[string]int, len(rows))
	positions := make(map[string]int, len(rows))
	for i, item := range rows {
		name := presentation.Display(item.Name)
		counts[name]++
		numbers[item.ID] = counts[name]
		positions[item.ID] = i + 1
	}
	global := make(map[string]bool, len(rows))
	renderName := func(item environment.Item) string {
		name := presentation.Display(item.Name)
		tag := ""
		switch {
		case global[item.ID]:
			tag = fmt.Sprintf(" #%d", positions[item.ID])
		case counts[name] > 1:
			tag = fmt.Sprintf(" [%d]", numbers[item.ID])
		}
		if tag == "" {
			return render.Clip(name, width, false, "…")
		}
		return render.Clip(name, width-render.Width(tag), false, "…") + tag
	}
	for {
		groups := make(map[string][]string, len(rows))
		for _, item := range rows {
			name := renderName(item)
			groups[name] = append(groups[name], item.ID)
		}
		changed := false
		for _, ids := range groups {
			if len(ids) < 2 {
				continue
			}
			for _, id := range ids {
				if !global[id] {
					global[id], changed = true, true
				}
			}
		}
		if !changed {
			break
		}
	}
	for _, item := range rows {
		names[item.ID] = renderName(item)
	}
	return names
}

func (u *terminalUI) renderRows(prefer []string) {
	previous, _ := u.selected()
	offset, _ := u.table.GetOffset()
	u.visible = environment.Filter{Query: u.query, Group: u.group, Status: u.probeStatus}.Apply(u.rows)
	u.rowIndex = make(map[int]int, len(u.visible))
	u.rowFocus = -1
	u.table.Clear().SetOffset(offset, 0)
	width := max(u.innerWidth, 34)
	tr := u.backend.lang.Text
	global := tr("Outside the library or unset")
	for _, item := range u.rows {
		if item.ID == u.globalID {
			global = item.Name
			break
		}
	}
	prefix := u.label("Global default")
	product := presentation.Bilingual(u.backend.lang, "Context library", "Kubernetes 配置库")
	if render.Width(product)+render.Width(u.switchScope)+15 > u.width {
		product = ""
	} else {
		product = "  /  " + product
	}
	u.header.SetText(u.theme.paint("KubeNav", presentation.Heading) + u.theme.paint(product+"  ·  "+u.switchScope, presentation.Plain) + "\n" +
		u.theme.paint(prefix+render.Clip(presentation.Display(global), max(1, u.width-2-render.Width(prefix)), false, "…"), presentation.Plain))
	u.renderFilters(width)
	if len(u.visible) == 0 {
		text := "No contexts match. Press / to change your search or x to clear filters."
		if len(u.rows) == 0 {
			text = "The library is empty. Press a or choose Import to add kubeconfigs."
		}
		for i, line := range presentation.Wrap(tr(text), width) {
			u.table.SetCell(i, 0, tuiCell(u.theme.paint(line, presentation.Plain)).SetSelectable(false))
		}
		u.table.Select(0, 0)
		u.legend.SetText("")
		u.legendRows = 0
		u.catalog.ResizeItem(u.legend, 0, 0)
		u.renderDetails()
		u.renderKeys()
		return
	}

	widths, columns := u.catalogColumns(width)
	var heading catalogListValues
	for i, col := range interaction.CatalogListColumns() {
		heading[i] = tr(col.Label)
	}
	u.table.SetCell(0, 0, tuiCell("    "+u.catalogLine(heading, widths, columns, presentation.Plain, true, "   ")).SetSelectable(false))
	names := catalogDisplayNames(u.rows, widths[interaction.CatalogListName])
	var marked bool
	byID := make(map[string]int, len(u.visible))
	row := 1
	for i, item := range u.visible {
		status := item.Status()
		values := catalogListValues{
			names[item.ID], interaction.SelectorNamespace(item, u.backend.lang), tr(status),
			kube.ServerOrigin(item.Server), item.Group, strings.Join(item.Tags, ", "),
		}
		mark := interaction.CurrentMark(item.ID, u.globalID)
		marked = marked || mark != ""
		if mark == "" {
			mark = " "
		}
		check := "[ ]"
		if _, checked := u.checked[item.ID]; checked {
			check = "[x]"
		}
		text := u.theme.paint(mark+" ", presentation.Heading) + u.catalogLine(values, widths, columns, interaction.CatalogListStatusRole(status), false, check)
		u.table.SetCell(row, 0, tuiCell(u.theme.cursor(false)+text).SetReference(text))
		u.rowIndex[row], byID[item.ID] = i, row
		row++
		if !slices.Contains(columns, interaction.CatalogListProbe) {
			for _, line := range presentation.Wrap(u.label("Status")+tr(status), width-4) {
				u.table.SetCell(row, 0, tuiCell("    "+u.theme.paint(line, interaction.CatalogListStatusRole(status))).SetSelectable(false))
				row++
			}
		}
	}
	cursor := 1
	if row := byID[previous.ID]; row != 0 {
		cursor = row
	}
	for _, id := range prefer {
		if row := byID[id]; row != 0 {
			cursor = row
			break
		}
	}
	u.table.Select(cursor, 0)
	u.renderFocus()
	u.renderLegend(width, marked)
	u.renderDetails()
	u.renderKeys()
}

func (u *terminalUI) catalogNoteRows() int {
	return max(0, u.height-tuiHeaderRows-tuiKeyRows-tuiMinCatalogTableRows)
}

func (u *terminalUI) renderLegend(width int, marked bool) {
	tr := u.backend.lang.Text
	defaultMark := tr("* = global default")
	legend := tr("Probe results are historical.")
	if marked {
		legend = defaultMark + "  ·  " + legend
	}
	lines := presentation.Wrap(legend, width)
	budget := u.catalogNoteRows() - u.filterRows
	if len(lines) > budget {
		// 行高不足时保留焦点与筛选计数，图例优先说明可见条目上的 *。
		lines = nil
		if marked && budget > 0 {
			lines = []string{defaultMark}
		}
	}
	u.legendRows = len(lines)
	u.legend.SetText(u.theme.paint(strings.Join(lines, "\n"), presentation.Plain))
	u.catalog.ResizeItem(u.legend, u.legendRows, 0)
}

func (u *terminalUI) catalogColumns(width int) (widths [interaction.CatalogListColumnCount]int, columns []int) {
	const marks = 8 // 光标、默认标记，以及名称右侧的勾选栏。
	lang := u.backend.lang
	columns = []int{interaction.CatalogListName, interaction.CatalogListProbe}
	remaining := width - marks - 2
	statusWidth := render.Width(lang.Text("Status"))
	for _, item := range u.visible {
		statusWidth = max(statusWidth, render.Width(lang.Text(item.Status())))
	}
	if remaining-statusWidth < 12 {
		// 小于常用屏宽时，不截断错误状态，改到续行。
		return [interaction.CatalogListColumnCount]int{interaction.CatalogListName: width - marks}, []int{interaction.CatalogListName}
	}
	nameIdeal := max(12, render.Width(lang.Text("Name")))
	for _, item := range u.visible {
		nameIdeal = max(nameIdeal, render.Width(presentation.Display(item.Name)))
	}
	nameWidth := min(nameIdeal, 30, remaining-statusWidth)
	widths[interaction.CatalogListName], widths[interaction.CatalogListProbe] = nameWidth, statusWidth
	remaining -= nameWidth + statusWidth
	add := func(col, minWidth, maxWidth int, value func(environment.Item) string) {
		ideal := 0
		for _, item := range u.visible {
			ideal = max(ideal, render.Width(presentation.Display(value(item))))
		}
		if ideal == 0 && col != interaction.CatalogListNamespace {
			return
		}
		ideal = max(ideal, render.Width(lang.Text(interaction.CatalogListColumns()[col].Label)))
		minWidth = min(ideal, max(minWidth, render.Width(lang.Text(interaction.CatalogListColumns()[col].Label))))
		if remaining >= minWidth+2 {
			widths[col] = min(ideal, maxWidth, remaining-2)
			remaining -= widths[col] + 2
			columns = append(columns, col)
		}
	}
	if u.width >= presentation.Narrow {
		add(interaction.CatalogListNamespace, 10, 20, func(item environment.Item) string { return interaction.SelectorNamespace(item, lang) })
	}
	if u.width >= presentation.Wide {
		add(interaction.CatalogListAPI, 23, 42, func(item environment.Item) string { return kube.ServerOrigin(item.Server) })
		add(interaction.CatalogListGroup, 8, 14, func(item environment.Item) string { return item.Group })
		add(interaction.CatalogListTags, 10, 18, func(item environment.Item) string { return strings.Join(item.Tags, ", ") })
	}
	widths[interaction.CatalogListName] += min(remaining, 30-widths[interaction.CatalogListName])
	return widths, columns
}

type catalogListValues [interaction.CatalogListColumnCount]string

func (u *terminalUI) catalogLine(values catalogListValues, widths [interaction.CatalogListColumnCount]int, columns []int, statusRole presentation.Role, heading bool, check string) string {
	var text strings.Builder
	for i, col := range columns {
		if i > 0 {
			text.WriteString("  ")
		}
		value := render.Clip(presentation.Display(orDash(values[col])), widths[col], col == interaction.CatalogListAPI, "…")
		role := presentation.Plain
		switch {
		case heading:
			role = presentation.Heading
		case col == interaction.CatalogListProbe:
			role = statusRole
		}
		text.WriteString(u.theme.paint(value, role))
		if i < len(columns)-1 || col == interaction.CatalogListName {
			text.WriteString(strings.Repeat(" ", widths[col]-render.Width(value)))
		}
		if col == interaction.CatalogListName {
			text.WriteString(" " + u.theme.paint(check, presentation.Plain))
		}
	}
	return text.String()
}

func (u *terminalUI) renderFilters(width int) {
	count := presentation.Bilingual(u.backend.lang, "%d/%d contexts", "%d/%d 个环境")
	role := presentation.Heading
	if u.table.HasFocus() {
		role = presentation.Focus
	}
	title := u.backend.lang.Text("Contexts")
	scope := title + "  " + fmt.Sprintf(count, len(u.visible), len(u.rows))
	parts := []string{scope}
	if len(u.checked) > 0 {
		hidden, missing := u.checkedOutsideView()
		tr := u.backend.lang.Text
		parts = append(parts, fmt.Sprintf(tr("%d checked"), len(u.checked)), fmt.Sprintf(tr("%d hidden by filters"), hidden))
		if missing > 0 {
			parts = append(parts, fmt.Sprintf(tr("%d missing"), missing))
		}
	}
	lines := tuiPack(parts, width)
	lines[0] = u.theme.paint(title, role) + u.theme.paint(strings.TrimPrefix(lines[0], title), presentation.Plain)
	for i := 1; i < len(lines); i++ {
		lines[i] = u.theme.paint(lines[i], presentation.Plain)
	}
	var active []string
	for _, f := range []interaction.DetailField{interaction.Field("Search", u.query), interaction.Field("Group", u.group), interaction.Field("Probe", u.backend.lang.Text(u.probeStatus))} {
		if f.Value != "" {
			label := u.label(f.Label)
			active = append(active, label+render.Clip(presentation.Display(f.Value), width-render.Width(label), false, "…"))
		}
	}
	for _, row := range tuiPack(active, width) {
		lines = append(lines, u.theme.paint(row, presentation.Plain))
	}
	u.filter.SetText(strings.Join(lines, "\n"))
	u.filterRows = len(lines)
	u.catalog.ResizeItem(u.filter, u.filterRows, 0)
}

func (u *terminalUI) entryFields(item environment.Item) [][]interaction.DetailField {
	item.Server = kube.ServerOrigin(item.Server)
	return interaction.EntryDetails(u.backend.lang, item, u.globalID, u.backend.directory.ConfigPath(item.ID))
}

func (u *terminalUI) renderDetails() {
	item, ok := u.selected()
	if !ok {
		u.details.SetText("")
		u.catalog.ResizeItem(u.details, 0, 0)
		return
	}
	width := max(u.innerWidth, 34)
	title := u.label("Selected context")
	lines := []string{u.theme.paint(title, presentation.Heading) + u.theme.paint(render.Clip(presentation.Display(item.Name), width-render.Width(title), false, "…"), presentation.Plain)}
	groups := u.entryFields(item)
	fields := []interaction.DetailField{groups[1][0], groups[1][3], groups[1][1], groups[1][4]}
	if u.width < presentation.Narrow {
		fields[0], fields[1] = fields[1], fields[0]
	}
	var summaries []string
	for _, f := range fields {
		label := u.label(f.Label)
		summaries = append(summaries, label+render.Clip(presentation.Display(orDash(f.Value)), width-render.Width(label), f.Label == "API Server", "…"))
	}
	for _, line := range tuiPack(summaries, width) {
		lines = append(lines, u.theme.paint(line, presentation.Plain))
	}
	available := max(0, u.catalogNoteRows()-u.filterRows-u.legendRows)
	height := min(len(lines), available, 3)
	if u.height < 16 {
		height = min(height, 2)
	}
	u.catalog.ResizeItem(u.details, height, 0)
	u.details.SetText(strings.Join(lines[:height], "\n"))
}

func (u *terminalUI) renderKeys() {
	lang := u.backend.lang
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
	lang := u.backend.lang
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
			u.setBusy(presentation.Bilingual(u.backend.lang, "Cancelling request…", "正在取消请求…"))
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
	u.input(label, strings.TrimSpace(u.backend.lang.Text(" (empty clears the filter)")), *value, func(text string, err error) {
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
	labels := []string{u.backend.lang.Text("All probe statuses")}
	for _, status := range statuses[1:] {
		labels = append(labels, u.backend.lang.Text(status))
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
		item, err := u.backend.directory.Item(selected.ID)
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
	l := u.backend.lang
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
