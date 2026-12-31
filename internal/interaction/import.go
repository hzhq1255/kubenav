package interaction

import (
	"context"
	"errors"
	"fmt"

	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
)

type ImportSelection struct {
	Names  []string
	All    bool
	Choose func(string, []importing.SourceContext) ([]string, error)
}

type importSourceLister interface {
	ImportSources(importing.ImportSource) ([]importing.Source, error)
}

func CollectImport(ctx context.Context, importer importSourceLister, input importing.ImportSource, metadata model.Metadata, selection ImportSelection) (importing.ImportDraft, []importing.ImportProblem, error) {
	draft := importing.NewImportDraft()
	sources, err := importer.ImportSources(input)
	if err != nil {
		return draft, nil, err
	}
	var problems []importing.ImportProblem
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return draft, nil, err
		}
		opened, err := source.Open(ctx)
		if err != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				return draft, nil, errors.Join(cancelled, err)
			}
			if Cancelled(err) {
				return draft, nil, err
			}
			problems = append(problems, importing.ImportProblem{Source: source.Label(), Err: err})
			continue
		}
		issues, err := selection.add(ctx, draft, opened, source.Label(), metadata)
		if err != nil {
			return draft, nil, err
		}
		problems = append(problems, issues...)
	}
	return draft, problems, ctx.Err()
}

func (selection ImportSelection) add(ctx context.Context, draft importing.ImportDraft, opened importing.OpenSource, label string, metadata model.Metadata) (problems []importing.ImportProblem, err error) {
	var selectionCancelled bool
	defer func() {
		if closeErr := opened.Close(); closeErr != nil {
			if selectionCancelled {
				err = errs.Wrap(errors.Join(closeErr, err), "operation cancelled; could not close the source")
			} else if err != nil {
				err = errors.Join(closeErr, err)
			} else {
				err = closeErr
			}
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	contexts := selection.Names
	if len(contexts) == 0 {
		options := opened.Contexts()
		if !selection.All && len(options) > 1 {
			contexts, err = selection.Choose(label, options)
			if err != nil {
				selectionCancelled = Cancelled(err)
				return nil, err
			}
		} else {
			for _, option := range options {
				contexts = append(contexts, option.Name)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return draft.Add(ctx, opened, contexts, metadata), nil
}

type ImportProgress struct{ Current, Total int }

func (p ImportProgress) Title(l i18n.Language) string {
	title := l.Text("Management info")
	if p.Total > 1 {
		return fmt.Sprintf("%s %d/%d", title, p.Current, p.Total)
	}
	return title
}

func EditImport(plan importing.ImportPlan, existing []model.Metadata, edit func(string, *model.Metadata, Suggestions, ImportProgress) error) error {
	var values Suggestions
	for _, metadata := range existing {
		values.Add(metadata)
	}
	items := plan.Items()
	var progress ImportProgress
	for _, item := range items {
		if item.Action == importing.ImportAdd {
			progress.Total++
		}
	}
	for i, item := range items {
		if item.Action != importing.ImportAdd {
			continue
		}
		metadata := item.Metadata
		progress.Current++
		if err := edit(item.Context, &metadata, values, progress); err != nil {
			return err
		}
		if err := plan.EditNew(i, metadata); err != nil {
			return err
		}
		values.Add(metadata)
	}
	return nil
}

var importActions = [...]string{
	importing.ImportAdd: "add", importing.ImportSkip: "skip",
	importing.ImportRefresh: "refresh", importing.ImportUnchanged: "unchanged",
}

var importReasons = [...]string{
	importing.ImportNew:               "new entry",
	importing.ImportIdentical:         "identical to",
	importing.ImportSameBatch:         "identical to an earlier item in this import",
	importing.ImportSameServerInBatch: "new entry; also uses an API Server shown above",
	importing.ImportRequiresRefresh:   "source changed; use --refresh for",
}

func ImportActionLabel(action importing.ImportAction) string { return importActions[action] }

func ImportReasonLabel(reason importing.ImportReason) string { return importReasons[reason] }

func ReadImportSource(kind importing.SourceKind, lang i18n.Language, ask func(string) (string, error)) (importing.ImportSource, error) {
	tr := lang.Text
	source := importing.ImportSource{Kind: kind}
	var err error
	switch kind {
	case importing.LocalFile:
		source.Locator, err = ask(tr("Local kubeconfig path (empty to cancel): "))
	case importing.LegacyFiles:
		return source, nil
	case importing.SSHHost:
		source.Locator, err = ask(tr("SSH alias, address or user@host (empty to cancel): "))
	}
	if err != nil {
		return source, err
	}
	if source.Locator == "" {
		return source, ErrCancelled
	}
	if source.Kind == importing.SSHHost {
		source.Path, err = ask(fmt.Sprintf(tr("Remote kubeconfig path [%s] (/cancel to cancel): "), importing.DefaultRemotePath))
		if source.Path == "/cancel" && err == nil {
			return source, ErrCancelled
		}
	}
	return source, err
}
