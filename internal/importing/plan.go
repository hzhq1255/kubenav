package importing

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type ImportItem struct {
	Refresh                     RefreshDiff
	Context, Server, ExistingID string
	Metadata                    model.Metadata
	Action                      ImportAction
	Reason                      ImportReason
	ExistingServer              bool
	Dependencies                []string
}

// ImportResult 按预览顺序列出成功新增和刷新的条目，跳过项不参与定位。
type ImportResult struct {
	IDs []string
}

type ImportPlan interface {
	Items() []ImportItem
	HasChanges() bool
	EditNew(int, model.Metadata) error
	Commit() (ImportResult, error)
}

type importPlan struct {
	store           transactionStore
	defaults        defaultGuard
	candidates      []candidate
	decisions       []importDecision
	refresh         bool
	byID            bool
	targets         map[string]refreshTarget
	existingServers map[string]bool
}

func (i importer) PlanImport(draft ImportDraft, refresh bool) (ImportPlan, []model.Metadata, error) {
	plan := &importPlan{store: i.store, defaults: i.defaults, candidates: slices.Clone(draft.items()), refresh: refresh}
	var metadata []model.Metadata
	err := plan.transaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		current := make(importSnapshot)
		plan.decisions, err = current.decide(tx, plan.candidates, entries, refresh)
		if err != nil {
			return err
		}
		for n, decision := range plan.decisions {
			if decision.Action != ImportRefresh {
				continue
			}
			index := slices.IndexFunc(entries, func(e model.Entry) bool { return e.ID == decision.ID })
			if err := plan.inspectTarget(entries[index], current.inspect(tx, entries[index])); err != nil {
				return err
			}
			plan.candidates[n].entry.SetMetadata(entries[index].Metadata())
		}
		// 同 API 地址仅用于预览提示，不参与写入判定。
		if slices.ContainsFunc(plan.decisions, func(d importDecision) bool { return d.Action == ImportAdd }) {
			plan.existingServers = make(map[string]bool, len(entries))
			for _, config := range current {
				if config.err == nil {
					plan.existingServers[config.details.Server] = true
				}
			}
		}
		slices.SortStableFunc(entries, func(a, b model.Entry) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		for _, entry := range entries {
			metadata = append(metadata, entry.Metadata())
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return plan, metadata, nil
}

func (i importer) PlanRefresh(ctx context.Context, id string) (ImportPlan, []ImportProblem, error) {
	plan := &importPlan{store: i.store, defaults: i.defaults, byID: true, refresh: true}
	var target model.Entry
	if err := plan.transaction(func(tx storage.Transaction) error {
		var err error
		target, err = environment.Find(tx, id)
		if err != nil {
			return err
		}
		return plan.inspectTarget(target, inspectConfig(tx, target))
	}); err != nil {
		return nil, nil, err
	}
	var source source
	switch SourceKind(target.Source.Kind) {
	case LocalFile:
		source = localSource(target.Source.Locator)
	case SSHHost:
		var err error
		source, err = sshSource(target.Source.Locator, target.Source.Path)
		if err != nil {
			return nil, nil, err
		}
		source.handoff = i.handoff
	default:
		return nil, nil, errUnsupportedSource
	}
	return plan.refreshSource(ctx, target, source)
}

func (plan *importPlan) refreshSource(ctx context.Context, target model.Entry, source Source) (result ImportPlan, problems []ImportProblem, err error) {
	opened, err := source.Open(ctx)
	if err != nil {
		if cancelErr := ctx.Err(); cancelErr != nil {
			return nil, nil, withCause(cancelErr, err)
		}
		// 前台恢复失败时，建连期间的 Ctrl-C 仅是次因。
		if errors.Is(err, context.Canceled) && !errors.Is(err, errSSHForeground) {
			return nil, nil, err
		}
		return plan, []ImportProblem{{Source: source.Label(), Err: err}}, nil
	}
	defer func() {
		if closeErr := opened.Close(); closeErr != nil {
			err = withCause(closeErr, ctx.Err())
		} else if cancelErr := ctx.Err(); cancelErr != nil {
			err = cancelErr
		} else {
			return
		}
		for _, problem := range problems {
			err = withCause(err, problem.Err)
		}
		result, problems = nil, nil
	}()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	var draft importDraft
	problems = draft.Add(ctx, opened, []string{target.Context}, target.Metadata())
	plan.candidates = draft.candidates
	if len(plan.candidates) != 0 {
		plan.decisions = []importDecision{{
			Action: ImportRefresh, Reason: ImportKeepMetadata,
			ID: target.ID, PreviousDigest: target.Digest,
		}}
	}
	return plan, problems, nil
}

func (p *importPlan) HasChanges() bool {
	return slices.ContainsFunc(p.decisions, func(d importDecision) bool {
		return d.Action.PlansWrite()
	})
}

func (p *importPlan) Items() []ImportItem {
	items := make([]ImportItem, 0, len(p.candidates))
	for i, item := range p.candidates {
		decision := p.decisions[i]
		preview := ImportItem{
			Context: item.entry.Context, Server: kube.ServerOrigin(item.details.Server), ExistingID: decision.ID,
			Metadata: item.entry.Metadata(), Action: decision.Action, Reason: decision.Reason,
			ExistingServer: p.existingServers[item.details.Server],
			Dependencies:   slices.Clone(item.details.Dependencies),
		}
		if decision.Action == ImportRefresh {
			preview.Refresh = p.targets[decision.ID].diff(item.details)
		}
		items = append(items, preview)
	}
	return items
}

func (p *importPlan) EditNew(index int, metadata model.Metadata) error {
	if index < 0 || index >= len(p.candidates) || p.decisions[index].Action != ImportAdd {
		return errors.New("management info can only be edited for new entries")
	}
	if err := metadata.Validate(); err != nil {
		return err
	}
	p.candidates[index].entry.SetMetadata(metadata)
	return nil
}

func (p *importPlan) Commit() (ImportResult, error) {
	var result ImportResult
	err := p.transaction(func(tx storage.Transaction) error {
		fresh, err := tx.List()
		if err != nil {
			return err
		}
		current := make(importSnapshot)
		if !p.byID {
			decisions, err := current.decide(tx, p.candidates, fresh, p.refresh)
			if err != nil {
				return err
			}
			if !slices.Equal(p.decisions, decisions) {
				return errStaleImport
			}
		}
		var changes []storage.Change
		for i, decision := range p.decisions {
			item := p.candidates[i]
			switch decision.Action {
			case ImportAdd:
				if err := item.entry.Metadata().Validate(); err != nil {
					return err
				}
				item.entry.ID, err = storage.NewID()
				if err != nil {
					return err
				}
				changes = append(changes, storage.Change{Entry: item.entry, Data: item.data})
			case ImportRefresh:
				target := p.targets[decision.ID]
				index := slices.IndexFunc(fresh, func(e model.Entry) bool { return e.ID == decision.ID })
				if index < 0 {
					return errStaleImport
				}
				global, err := p.defaults.DefaultReferences(decision.ID)
				if err != nil {
					return err
				}
				if !target.matches(fresh[index], current.inspect(tx, fresh[index]), global) {
					return errStaleImport
				}
				changes = append(changes, storage.NewRefreshChange(fresh[index], target.diskDigest, item.data))
			}
		}
		if err := tx.Apply(changes); err != nil {
			return err
		}
		for _, change := range changes {
			result.IDs = append(result.IDs, change.Entry.ID)
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

// 每次库事务独立读取，去重、同地址提示和刷新复核复用同一次检查。
type importSnapshot map[string]inspectedConfig

type inspectedConfig struct {
	details kube.Details
	digest  string
	err     error
}

func inspectConfig(tx storage.Transaction, entry model.Entry) inspectedConfig {
	var config inspectedConfig
	config.details, config.digest, config.err = environment.InspectCurrent(tx, entry)
	return config
}

func (s importSnapshot) inspect(tx storage.Transaction, entry model.Entry) inspectedConfig {
	if config, ok := s[entry.ID]; ok {
		return config
	}
	config := inspectConfig(tx, entry)
	s[entry.ID] = config
	return config
}

func (s importSnapshot) decide(tx storage.Transaction, items []candidate, entries []model.Entry, refresh bool) ([]importDecision, error) {
	input := make([]importCandidate, 0, len(items))
	for _, item := range items {
		input = append(input, importCandidate{
			Source: item.entry.Source, ExactSource: item.exact, Context: item.entry.Context, Digest: item.entry.Digest, Server: item.details.Server,
		})
	}
	// 先按来源和 context 绑定刷新目标。纯刷新只需读取命中的条目。
	var bound []importDecision
	var replacements map[string]string
	if refresh {
		var err error
		bound, err = planImport(input, entries, true)
		if err != nil || !slices.ContainsFunc(bound, func(d importDecision) bool { return d.Action != ImportRefresh }) {
			return bound, err
		}
		replacements = make(map[string]string)
		for i, decision := range bound {
			if decision.Action == ImportRefresh {
				replacements[decision.ID] = input[i].Digest
			}
		}
	}
	// 新来源只与整批提交后仍保留的配置去重，不依赖候选顺序。
	// 仅改判定副本；原目录和磁盘摘要仍由刷新目标分别复核。
	retained := slices.Clone(entries)
	for i, entry := range entries {
		if digest, ok := replacements[entry.ID]; ok {
			retained[i].Digest = digest
		} else if config := s.inspect(tx, entry); config.err == nil {
			retained[i].Digest = config.digest
		}
	}
	decisions, err := planImport(input, retained, refresh)
	if err != nil {
		return nil, err
	}
	// 刷新决策的 PreviousDigest 必须保留原目录摘要。
	for i, decision := range bound {
		if decision.Action == ImportRefresh {
			decisions[i] = decision
		}
	}
	return decisions, nil
}
