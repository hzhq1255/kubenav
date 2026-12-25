package importconfig

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/localfs"
	api "k8s.io/client-go/tools/clientcmd/api"
)

type Importer interface {
	WithSSHHandoff(SSHHandoff) Importer
	ImportSources(ImportSource) ([]Source, error)
	PlanImport(ImportDraft, bool) (ImportPlan, []catalog.Metadata, error)
	PlanRefresh(context.Context, string) (ImportPlan, []ImportProblem, error)
}

type transactionStore interface {
	InTransaction(func(library.Transaction) error) error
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
	origin    catalog.Source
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
	return source{origin: catalog.Source{Kind: string(LocalFile), Locator: path}, suggested: name}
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
	s.origin.Locator = localLocator(s.origin.ImportKey().Locator, dir)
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
	prepare(context.Context, []string, catalog.Metadata) ([]candidate, []ImportProblem)
}

type openSource struct {
	source  source
	config  *api.Config
	exact   catalog.Source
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
	Add(context.Context, OpenSource, []string, catalog.Metadata) []ImportProblem
	items() []candidate
}

type importDraft struct {
	candidates []candidate
}

func NewImportDraft() ImportDraft { return &importDraft{} }

func (d *importDraft) items() []candidate { return d.candidates }

type candidate struct {
	entry   catalog.Entry
	data    []byte
	details kube.Details
	exact   catalog.Source
}

func (d *importDraft) Add(ctx context.Context, opened OpenSource, contexts []string, metadata catalog.Metadata) []ImportProblem {
	candidates, problems := opened.prepare(ctx, contexts, metadata)
	d.candidates = append(d.candidates, candidates...)
	return problems
}

func (opened openSource) prepare(ctx context.Context, contexts []string, metadata catalog.Metadata) ([]candidate, []ImportProblem) {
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
		entry := catalog.Entry{Digest: library.Digest(data), Context: name, Source: source.origin}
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
