package importconfig

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/localfs"
	"github.com/hzhq1255/kubenav/internal/storage"
	api "k8s.io/client-go/tools/clientcmd/api"
)

type Importer interface {
	WithSSHHandoff(SSHHandoff) Importer
	ImportSources(ImportSource) ([]Source, error)
	PlanImport(ImportDraft, bool) (ImportPlan, []model.Metadata, error)
	PlanRefresh(context.Context, string) (ImportPlan, []ImportProblem, error)
}

type transactionStore interface {
	InTransaction(func(storage.Transaction) error) error
}

type defaultGuard interface {
	WithDefaultLock(func() error) error
	DefaultReferences(id string) (bool, error)
}

func New(home string, store transactionStore, defaults defaultGuard) Importer {
	return importer{home: home, store: store, defaults: defaults}
}

type SourceKind string

const (
	LocalFile   SourceKind = "file"
	LegacyFiles SourceKind = "legacy"
	SSHHost     SourceKind = "ssh"
)

type ImportSource struct {
	Kind    SourceKind
	Locator string // 本地路径或 SSH 目的地址
	Path    string // 远端文件路径
}

type Source interface {
	Label() string
	Open(context.Context) (OpenSource, error)
}

type source struct {
	origin    model.Source
	ssh       string
	handoff   SSHHandoff
	suggested string
	read      func(context.Context, string) ([]byte, error)
	resolve   func(string) (string, error)
}

// importer 管理来源、导入计划和按稳定 ID 刷新。
type importer struct {
	home     string
	store    transactionStore
	handoff  SSHHandoff
	defaults defaultGuard
}

// 交接只属于当前操作，不能让其他来源或非交互调用继承。
func (i importer) WithSSHHandoff(handoff SSHHandoff) Importer {
	i.handoff = handoff
	return i
}

func (s source) Label() string {
	if s.origin.Kind == string(SSHHost) {
		return s.origin.Locator + ":" + s.origin.Path
	}
	return s.origin.Locator
}

func (i importer) ImportSources(request ImportSource) ([]Source, error) {
	switch request.Kind {
	case LocalFile:
		path, err := localfs.Absolute(i.home, request.Locator)
		if err != nil {
			return nil, err
		}
		return []Source{localSource(path)}, nil
	case LegacyFiles:
		files, err := filepath.Glob(filepath.Join(i.home, ".kube", "config-*"))
		if err != nil {
			return nil, err
		}
		var sources []Source
		for _, path := range files {
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				source := localSource(path)
				source.suggested = strings.TrimPrefix(filepath.Base(path), "config-")
				sources = append(sources, source)
			}
		}
		if len(sources) == 0 {
			return nil, errors.New("no legacy config-* files found")
		}
		return sources, nil
	case SSHHost:
		source, err := newSSHSource(request.Locator, request.Path)
		if err != nil {
			return nil, err
		}
		source.handoff = i.handoff
		return []Source{source}, nil
	default:
		return nil, errors.New("unknown source")
	}
}

// 旧来源保存清理后的路径。只有入口目录相同，才能同时保证主文件与相对引用的基准一致。
func localLocator(path, dir string) string {
	clean := filepath.Clean(path)
	if strings.Contains(path, "/../") {
		actual, err := os.Stat(dir)
		if err != nil {
			return path
		}
		old, err := os.Stat(filepath.Dir(clean))
		if err != nil || !os.SameFile(actual, old) {
			return path
		}
	}
	return clean
}

func localSource(path string) source {
	_, base := filepath.Split(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if name == "" {
		name = base
	}
	return source{origin: model.Source{Kind: string(LocalFile), Locator: path}, suggested: name}
}

// 在读取主文件前固定本次打开的入口目录，选择 context 期间软链轮换不会改变引用基准。
func (s *source) bindLocal() error {
	path := s.origin.Locator
	dir, base := filepath.Split(path)
	resolved, err := localfs.ResolveDir(dir)
	if err != nil {
		return errors.New("cannot open file")
	}
	dir = strings.TrimSuffix(resolved, "/") + "/"
	s.origin.Locator = localLocator(catalog.ImportKey(s.origin).Locator, dir)
	// 等价入口共用同一命令基准，命令自身的 .. 仍交给后续客户端解析。
	commandDir, _ := filepath.Split(s.origin.Locator)
	s.resolve = func(command string) (string, error) {
		if strings.ContainsRune(command, filepath.Separator) && !filepath.IsAbs(command) {
			resolved := commandDir + command
			if strings.Contains(resolved, "/../") {
				return resolved, nil
			}
			return filepath.Clean(resolved), nil
		}
		return command, nil
	}
	s.read = func(_ context.Context, reference string) ([]byte, error) {
		if reference == "" {
			reference = base
		}
		if !filepath.IsAbs(reference) {
			reference = dir + reference
		}
		return kube.ReadFile(reference)
	}
	return nil
}

// OpenSource 将凭据保留在应用层。界面只读取上下文名称和展示所需信息，不读取 kubeconfig 正文。
type OpenSource interface {
	Close() error
	Contexts() []SourceContext
	prepare(context.Context, []string, model.Metadata) ([]candidate, []ImportProblem)
}

type openSource struct {
	source  source
	config  *api.Config
	exact   model.Source
	control *sshControl
}

func (s openSource) Close() error {
	if s.control != nil {
		return s.control.Close()
	}
	return nil
}

func (s source) Open(ctx context.Context) (opened OpenSource, err error) {
	result := openSource{exact: s.origin}
	switch SourceKind(s.origin.Kind) {
	case LocalFile:
		if err := s.bindLocal(); err != nil {
			return nil, err
		}
	case SSHHost:
		if s.handoff != nil {
			result.control, err = openSSHControl(ctx, s.ssh, s.origin.Locator, s.handoff)
			if err != nil {
				return nil, err
			}
			defer func() {
				if err != nil {
					err = errors.Join(err, result.Close())
				}
			}()
		}
		if err := s.bindSSH(ctx, result.control); err != nil {
			return nil, err
		}
	}
	data, err := s.read(ctx, "")
	if err != nil {
		return nil, err
	}
	result.config, err = kube.Parse(data)
	if err != nil {
		return nil, err
	}
	result.source = s
	return result, nil
}

type SourceContext struct {
	Name    string
	Current bool
	Details kube.Details
	Problem error
}

func (s openSource) Contexts() []SourceContext {
	var contexts []SourceContext
	for _, name := range kube.Contexts(s.config) {
		details, err := kube.Describe(s.config, name)
		details.Server = kube.ServerOrigin(details.Server)
		contexts = append(contexts, SourceContext{name, name == s.config.CurrentContext, details, err})
	}
	return contexts
}

type ImportProblem struct {
	Source, Context string
	Err             error
}

type ImportDraft interface {
	Add(context.Context, OpenSource, []string, model.Metadata) []ImportProblem
	items() []candidate
}

type importDraft struct {
	candidates []candidate
}

func NewImportDraft() ImportDraft { return &importDraft{} }

func (d *importDraft) items() []candidate { return d.candidates }

type candidate struct {
	entry   model.Entry
	data    []byte
	details kube.Details
	exact   model.Source
}

func (d *importDraft) Add(ctx context.Context, opened OpenSource, contexts []string, metadata model.Metadata) []ImportProblem {
	candidates, problems := opened.prepare(ctx, contexts, metadata)
	d.candidates = append(d.candidates, candidates...)
	return problems
}

func (opened openSource) prepare(ctx context.Context, contexts []string, metadata model.Metadata) ([]candidate, []ImportProblem) {
	contexts = uniqueContexts(contexts)
	source := opened.source
	var problems []ImportProblem
	var candidates []candidate
	for _, name := range contexts {
		data, details, err := kube.Single(opened.config, name, func(path string) ([]byte, error) {
			return source.read(ctx, path)
		}, source.resolve)
		if err != nil {
			problems = append(problems, ImportProblem{source.Label(), name, err})
			continue
		}
		entry := model.Entry{Digest: storage.Digest(data), Context: name, Source: source.origin}
		entry.SetMetadata(metadata)
		if entry.Name == "" {
			entry.Name = source.suggested
			if len(contexts) > 1 {
				entry.Name += "/" + name
			}
		}
		candidates = append(candidates, candidate{entry, data, details, opened.exact})
	}
	return candidates, problems
}

func uniqueContexts(contexts []string) []string {
	seen := make(map[string]bool, len(contexts))
	unique := make([]string, 0, len(contexts))
	for _, name := range contexts {
		if !seen[name] {
			seen[name] = true
			unique = append(unique, name)
		}
	}
	return unique
}

type ImportItem struct {
	Refresh                     RefreshDiff
	Context, Server, ExistingID string
	Metadata                    model.Metadata
	Action                      catalog.ImportAction
	Reason                      catalog.ImportReason
	ExistingServer              bool
	Dependencies                []string
}

type ImportPlan interface {
	Items() []ImportItem
	HasChanges() bool
	EditNew(int, model.Metadata) error
	Commit() (int, error)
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
			if decision.Action != catalog.ImportRefresh {
				continue
			}
			index := slices.IndexFunc(entries, func(e model.Entry) bool { return e.ID == decision.ID })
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

func (i importer) PlanRefresh(ctx context.Context, id string) (result ImportPlan, problems []ImportProblem, err error) {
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

func (p *importPlan) EditNew(index int, metadata model.Metadata) error {
	if index < 0 || index >= len(p.candidates) || p.decisions[index].Action != catalog.ImportAdd {
		return errors.New("management info can only be edited for new entries")
	}
	if err := metadata.Validate(); err != nil {
		return err
	}
	p.candidates[index].entry.SetMetadata(metadata)
	return nil
}

func (p *importPlan) Commit() (int, error) {
	var count int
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
			case catalog.ImportAdd:
				if err := item.entry.Metadata().Validate(); err != nil {
					return err
				}
				item.entry.ID, err = storage.NewID()
				if err != nil {
					return err
				}
				changes = append(changes, storage.Change{Entry: item.entry, Data: item.data})
			case catalog.ImportRefresh:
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
		count = len(changes)
		return nil
	})
	return count, err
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

func (s importSnapshot) decide(tx storage.Transaction, items []candidate, entries []model.Entry, refresh bool) ([]catalog.ImportDecision, error) {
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
