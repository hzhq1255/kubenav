package importconfig

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/managed"
)

type ImportItem struct {
	Refresh                     RefreshDiff
	Context, Server, ExistingID string
	Metadata                    catalog.Metadata
	Action                      catalog.ImportAction
	Reason                      catalog.ImportReason
	ExistingServer              bool
	Dependencies                []string
}

// ImportResult 仅在事务成功后返回，IDs 按预览顺序列出新增和刷新的条目，不含跳过项。
type ImportResult struct {
	IDs []string
}

type ImportPlan interface {
	Items() []ImportItem
	HasChanges() bool
	EditNew(int, catalog.Metadata) error
	Commit() (ImportResult, error)
}

type importPlan struct {
	store           transactionStore
	defaults        defaultGuard
	candidates      []candidate
	decisions       []catalog.ImportDecision
	refresh         bool
	byID            bool
	targets         map[string]refreshTarget
	existingServers map[string]bool
}

func (i importer) PlanImport(draft ImportDraft, refresh bool) (ImportPlan, []catalog.Metadata, error) {
	plan := &importPlan{store: i.store, defaults: i.defaults, candidates: slices.Clone(draft.items()), refresh: refresh}
	var metadata []catalog.Metadata
	err := plan.transaction(func(tx library.Transaction) error {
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
			if decision.Action != catalog.ImportRefresh {
				continue
			}
			index := slices.IndexFunc(entries, func(e catalog.Entry) bool { return e.ID == decision.ID })
			if err := plan.inspectTarget(entries[index], current.inspect(tx, entries[index])); err != nil {
				return err
			}
			plan.candidates[n].entry.SetMetadata(entries[index].Metadata())
		}
		// 同 API 地址仅用于预览提示，不参与写入判定。
		if slices.ContainsFunc(plan.decisions, func(d catalog.ImportDecision) bool { return d.Action == catalog.ImportAdd }) {
			plan.existingServers = make(map[string]bool, len(entries))
			for _, config := range current {
				if config.err == nil {
					plan.existingServers[config.details.Server] = true
				}
			}
		}
		slices.SortStableFunc(entries, func(a, b catalog.Entry) int {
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

func (i importer) PlanRefresh(ctx context.Context, id string) (result ImportPlan, problems []ImportProblem, err error) {
	plan := &importPlan{store: i.store, defaults: i.defaults, byID: true, refresh: true}
	var target catalog.Entry
	if err := plan.transaction(func(tx library.Transaction) error {
		var err error
		target, err = managed.Find(tx, id)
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
		source, err = sshSource(target.Source.Locator, target.Source.Path)
		if err != nil {
			return nil, nil, err
		}
		source.handoff = i.handoff
	default:
		return nil, nil, errors.New("This entry has no supported import source.")
	}
	opened, err := source.Open(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if errors.Is(err, context.Canceled) {
			return nil, nil, err
		}
		return plan, []ImportProblem{{Source: source.Label(), Err: err}}, nil
	}
	defer func() {
		if closeErr := opened.Close(); closeErr != nil {
			result, problems, err = nil, nil, closeErr
		} else if ctx.Err() != nil {
			result, problems, err = nil, nil, ctx.Err()
		}
	}()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	var draft importDraft
	problems = draft.Add(ctx, opened, []string{target.Context}, target.Metadata())
	plan.candidates = draft.candidates
	if len(plan.candidates) != 0 {
		plan.decisions = []catalog.ImportDecision{{
			Action: catalog.ImportRefresh, Reason: catalog.ImportKeepMetadata,
			ID: target.ID, PreviousDigest: target.Digest,
		}}
	}
	return plan, problems, nil
}

func (p *importPlan) HasChanges() bool {
	return slices.ContainsFunc(p.decisions, func(d catalog.ImportDecision) bool {
		return d.Action == catalog.ImportAdd || d.Action == catalog.ImportRefresh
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
		if decision.Action == catalog.ImportRefresh {
			preview.Refresh = p.targets[decision.ID].diff(item.details)
		}
		items = append(items, preview)
	}
	return items
}

func (p *importPlan) EditNew(index int, metadata catalog.Metadata) error {
	if index < 0 || index >= len(p.candidates) || p.decisions[index].Action != catalog.ImportAdd {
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
	err := p.transaction(func(tx library.Transaction) error {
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
		var changes []library.Change
		for i, decision := range p.decisions {
			item := p.candidates[i]
			switch decision.Action {
			case catalog.ImportAdd:
				if err := item.entry.Metadata().Validate(); err != nil {
					return err
				}
				item.entry.ID, err = library.NewID()
				if err != nil {
					return err
				}
				changes = append(changes, library.Change{Entry: item.entry, Data: item.data})
			case catalog.ImportRefresh:
				target := p.targets[decision.ID]
				index := slices.IndexFunc(fresh, func(e catalog.Entry) bool { return e.ID == decision.ID })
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
				changes = append(changes, library.NewRefreshChange(fresh[index], target.diskDigest, item.data))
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

func inspectConfig(tx library.Transaction, entry catalog.Entry) inspectedConfig {
	var config inspectedConfig
	config.details, config.digest, config.err = managed.InspectCurrent(tx, entry)
	return config
}

func (s importSnapshot) inspect(tx library.Transaction, entry catalog.Entry) inspectedConfig {
	if config, ok := s[entry.ID]; ok {
		return config
	}
	config := inspectConfig(tx, entry)
	s[entry.ID] = config
	return config
}

func (s importSnapshot) decide(tx library.Transaction, items []candidate, entries []catalog.Entry, refresh bool) ([]catalog.ImportDecision, error) {
	input := make([]catalog.ImportCandidate, 0, len(items))
	for _, item := range items {
		input = append(input, catalog.ImportCandidate{
			Source: item.entry.Source, ExactSource: item.exact, Context: item.entry.Context, Digest: item.entry.Digest, Server: item.details.Server,
		})
	}
	// 先按来源和 context 绑定刷新目标。纯刷新只需读取命中的条目。
	var bound []catalog.ImportDecision
	var replacements map[string]string
	if refresh {
		var err error
		bound, err = catalog.PlanImport(input, entries, true)
		if err != nil || !slices.ContainsFunc(bound, func(d catalog.ImportDecision) bool { return d.Action != catalog.ImportRefresh }) {
			return bound, err
		}
		replacements = make(map[string]string)
		for i, decision := range bound {
			if decision.Action == catalog.ImportRefresh {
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
	decisions, err := catalog.PlanImport(input, retained, refresh)
	if err != nil {
		return nil, err
	}
	// 刷新决策的 PreviousDigest 必须保留原目录摘要。
	for i, decision := range bound {
		if decision.Action == catalog.ImportRefresh {
			decisions[i] = decision
		}
	}
	return decisions, nil
}
