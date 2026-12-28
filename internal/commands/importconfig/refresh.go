package importconfig

import (
	"errors"
	"strings"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

var errStaleImport = errors.New("directory changed after preview; re-run import")

type RefreshConfig struct {
	Server, Namespace string
	NamespaceImplicit bool
}

// RefreshDiff 只用于刷新。共享影响指直接引用受管文件的终端，不含已复制的独立会话。
type RefreshDiff struct {
	Source                                      model.Source
	Before, After                               RefreshConfig
	PathChanged                                 bool
	GlobalDefault, AffectsShared, ClearsHistory bool
}

func refreshConfig(d kube.Details) (RefreshConfig, string) {
	origin := kube.ServerOrigin(d.Server)
	// kube.Describe 已移除查询串和片段。保留转义后的路径用于内部比较，不放进预览。
	path := strings.TrimPrefix(d.Server, origin)
	return RefreshConfig{Server: origin, Namespace: d.Namespace, NamespaceImplicit: d.NamespaceImplicit}, path
}

type refreshTarget struct {
	entry      model.Entry
	diskDigest string
	before     RefreshConfig
	beforePath string
	global     bool
}

func (t refreshTarget) diff(after kube.Details) RefreshDiff {
	config, path := refreshConfig(after)
	return RefreshDiff{
		Source: t.entry.Source, Before: t.before, After: config, PathChanged: t.beforePath != path,
		GlobalDefault: t.global, AffectsShared: true, ClearsHistory: true,
	}
}

// 仅在刷新时同时持有两把锁。读取来源和等待确认均在回调之外。
func (p *importPlan) transaction(fn func(storage.Transaction) error) error {
	if !p.refresh {
		return p.store.InTransaction(fn)
	}
	return p.defaults.WithDefaultLock(func() error { return p.store.InTransaction(fn) })
}

func (p *importPlan) inspectTarget(entry model.Entry, config inspectedConfig) error {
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
	before, path := refreshConfig(config.details)
	p.targets[entry.ID] = refreshTarget{
		entry: entry, diskDigest: config.digest, before: before, beforePath: path, global: global,
	}
	return nil
}

func (t refreshTarget) matches(entry model.Entry, config inspectedConfig, global bool) bool {
	return entry.ID == t.entry.ID && entry.Digest == t.entry.Digest && entry.Context == t.entry.Context &&
		entry.Source == t.entry.Source && entry.SameMetadata(t.entry) && t.global == global &&
		config.err == nil && config.digest == t.diskDigest
}
