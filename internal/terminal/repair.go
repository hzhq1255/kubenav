package terminal

import (
	"context"
	"errors"
	"flag"
	"strings"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
	"github.com/spf13/cobra"
)

func (a app) newRepairCommand() *cobra.Command {
	return flagCommand("repair ID --from FILE", "Preview and repair a damaged entry by full ID", func(fs *flag.FlagSet) func([]string) error {
		from := fs.String("from", "", "Use this trusted local kubeconfig for repair")
		return func(args []string) error {
			if len(args) != 1 || strings.TrimSpace(*from) == "" {
				return flagSyntax
			}
			return a.repair(args[0], *from)
		}
	})
}

func (a app) repair(id, from string) error {
	// 修复必须直接使用专用读取路径，普通目录读取可能因 v1 迁移失败而拒绝访问。
	plan, err := a.repairer.PlanRepair(context.Background(), id, from)
	if err != nil {
		return interaction.RepairPreviewError(err)
	}
	preview := plan.Preview()
	u, output := newPreviewUI(a.console.out, a.lang)
	u.heading(a.lang.Text("Repair preview"))
	u.fields(presentation.Indent, interaction.RepairFields(a.lang, preview)...)
	for _, note := range interaction.RepairNotes(preview) {
		u.note(a.lang.Text(note), presentation.Warning)
	}
	u.note(a.lang.Text(interaction.RepairRescueWarning), presentation.Warning)
	if output.err != nil {
		return errors.New("cannot display repair preview")
	}
	if err := a.console.confirm(a.lang.Text(interaction.RepairQuestion)); err != nil {
		if errors.Is(err, interaction.ErrCancelled) {
			return err
		}
		return errors.New("cannot complete repair confirmation")
	}
	if err := plan.Commit(); err != nil {
		return interaction.RepairCommitError(err)
	}
	return newCLIUI(a.out, a.lang).result("Repaired entry", preview.Name, presentation.Success)
}

func (u *terminalUI) repairSelected() {
	selected, ok := u.selected()
	if !ok {
		return
	}
	id := selected.ID
	u.runTask("Repair entry", func() (tuiOutcome, error) {
		l := u.backend.lang
		// 目录画面可能过时；仅用所选 ID 重查，不用条目名称或旧行号。
		item, err := u.backend.directory.Item(id)
		if err != nil {
			if errors.Is(err, environment.ErrEntryMissing) {
				return tuiOutcome{reload: true}, environment.ErrEntryMissing
			}
			return tuiOutcome{}, locale.WithMessage(err, "cannot check the selected entry for repair")
		}
		if item.ConfigProblem == nil {
			result := tuiOutcome{notice: presentation.Note{Text: l.Text("Repair is only for damaged entries."), Role: presentation.Plain}}
			if selected.ConfigProblem != nil {
				result.reload = true
				result.focus = []string{id}
			}
			return result, nil
		}
		path, err := u.askRaw("Repair · local kubeconfig", l.Text("Use a trusted local file with the original context. Leave blank to cancel."))
		// 只检查是否留空，不改动文件名中有意义的空白。
		if err != nil || strings.TrimSpace(path) == "" {
			return tuiOutcome{}, cancelledIfEmpty(err)
		}
		var plan importing.RepairPlan
		err = u.cancellable(l.Text("Preparing repair preview…"), func(ctx context.Context) error {
			var err error
			plan, err = u.backend.repairer.PlanRepair(ctx, id, path)
			return err
		})
		if err != nil {
			return tuiOutcome{}, interaction.RepairPreviewError(err)
		}
		preview := plan.Preview()
		doc := tuiDocument{{fields: interaction.RepairFields(l, preview)}}
		for _, note := range interaction.RepairNotes(preview) {
			doc[0].notes = append(doc[0].notes, presentation.Note{Text: l.Text(note), Role: presentation.Warning})
		}
		if err := u.confirm("Repair preview", doc, interaction.RepairQuestion, "Repair", l.Text(interaction.RepairRescueWarning)); err != nil {
			return tuiOutcome{}, err
		}
		if err := plan.Commit(); err != nil {
			return tuiOutcome{reload: true, focus: []string{id}}, interaction.RepairCommitError(err)
		}
		return tuiOutcome{notice: u.resultNote("Repaired entry", preview.Name, presentation.Success), reload: true, focus: []string{preview.ID}}, nil
	})
}
