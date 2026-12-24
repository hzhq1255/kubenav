package importconfig

import (
	"errors"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
)

var errStaleImport = errors.New("directory changed after preview; re-run import")

type RefreshConfig struct {
	Server, Namespace string
	NamespaceImplicit bool
}

// RefreshDiff 只用于刷新。共享影响指直接引用受管文件的终端，不含已复制的独立会话。
type RefreshDiff struct {
	Source                                      catalog.Source
	Before, After                               RefreshConfig
	GlobalDefault, AffectsShared, ClearsHistory bool
}

func refreshConfig(d kube.Details) RefreshConfig {
	return RefreshConfig{Server: d.Server, Namespace: d.Namespace, NamespaceImplicit: d.NamespaceImplicit}
}

type refreshTarget struct {
	entry      catalog.Entry
	diskDigest string
	before     RefreshConfig
	global     bool
}

func (t refreshTarget) diff(after kube.Details) RefreshDiff {
	return RefreshDiff{
		Source: t.entry.Source, Before: t.before, After: refreshConfig(after),
		GlobalDefault: t.global, AffectsShared: true, ClearsHistory: true,
	}
}

// 仅在刷新时同时持有两把锁。读取来源和等待确认均在回调之外。
func (p *importPlan) transaction(fn func(library.Transaction) error) error {
	if !p.refresh {
		return p.store.InTransaction(fn)
	}
	return p.defaults.WithDefaultLock(func() error { return p.store.InTransaction(fn) })
}

func (p *importPlan) inspectTarget(entry catalog.Entry, config inspectedConfig) error {
	if config.err != nil {
		return config.err
	}
	global, err := p.defaults.DefaultReferences(entry.ID)
	if err != nil {
		return err
	}
	if p.targets == nil {
		p.targets = make(map[string]refreshTarget)
	}
	p.targets[entry.ID] = refreshTarget{
		entry: entry, diskDigest: config.digest, before: refreshConfig(config.details), global: global,
	}
	return nil
}

func (t refreshTarget) matches(entry catalog.Entry, config inspectedConfig, global bool) bool {
	return entry.ID == t.entry.ID && entry.Digest == t.entry.Digest && entry.Context == t.entry.Context &&
		entry.Source == t.entry.Source && entry.SameMetadata(t.entry) && t.global == global &&
		config.err == nil && config.digest == t.diskDigest
}
