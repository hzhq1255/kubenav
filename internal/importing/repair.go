package importing

import (
	"context"
	"errors"

	"github.com/hzhq1255/kubenav/internal/common/localfs"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type Repairer interface {
	PlanRepair(ctx context.Context, id, path string) (RepairPlan, error)
}

type RepairPlan interface {
	Preview() RepairPreview
	Commit() error
}

type RepairFault string

const (
	RepairInvalidConfig     RepairFault = "invalid-config"
	RepairContextMismatch   RepairFault = "context-mismatch"
	RepairInvalidReferences RepairFault = "invalid-references"
)

type RepairPreview struct {
	ID, Name, Context          string
	Fault                      RepairFault
	Server, Namespace          string
	BackupPath                 string
	ClearsProbe, AffectsShared bool
}

var ErrRepairNotNeeded = errors.New("managed kubeconfig is valid; repair is unnecessary")

type repairStore interface {
	PrepareRepair(id string) (storage.RepairTarget, []byte, error)
	Repair(target storage.RepairTarget, candidate []byte) error
}

type repairer struct {
	home  string
	store repairStore
}

func NewRepairer(home string, store repairStore) Repairer {
	return repairer{home: home, store: store}
}

type repairPlan struct {
	store     repairStore
	target    storage.RepairTarget
	candidate []byte
	preview   RepairPreview
}

func (p *repairPlan) Preview() RepairPreview { return p.preview }

func (p *repairPlan) Commit() error {
	return p.store.Repair(p.target, p.candidate)
}

func (r repairer) PlanRepair(ctx context.Context, id, path string) (RepairPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, original, err := r.store.PrepareRepair(id)
	if err != nil {
		return nil, err
	}
	entry := target.Entry
	// 合法的外部修改留给正常读取路径接管，修复预览不更新目录摘要。
	if _, err := kube.InspectManaged(original, entry.Context); err == nil {
		return nil, ErrRepairNotNeeded
	}
	fault := repairFault(original, entry.Context)
	file, err := localfs.Absolute(r.home, path)
	if err != nil {
		return nil, err
	}
	opened, err := localSource(file).Open(ctx)
	if err != nil {
		return nil, err
	}
	// 解析时已拒绝重复名称；只展开原 context 的引用，不回退到 current-context。
	items, problems := opened.prepare(ctx, []string{entry.Context}, model.Metadata{})
	if err := opened.Close(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(problems) != 0 {
		return nil, problems[0].Err
	}
	data := items[0].data
	details, err := kube.InspectManaged(data, entry.Context)
	if err != nil {
		return nil, err
	}
	return &repairPlan{
		store: r.store, target: target, candidate: data,
		preview: RepairPreview{
			ID: entry.ID, Name: entry.Name, Context: entry.Context, Fault: fault,
			Server: kube.ServerOrigin(details.Server), Namespace: details.Namespace, BackupPath: target.BackupPath,
			ClearsProbe: true, AffectsShared: true,
		},
	}, nil
}

// 仅在受管校验失败后分类，不向界面传递原件或解析器错误。
func repairFault(data []byte, expected string) RepairFault {
	config, err := kube.Parse(data)
	if err != nil {
		return RepairInvalidConfig
	}
	if len(config.Contexts) != 1 || config.CurrentContext != expected || config.Contexts[expected] == nil {
		return RepairContextMismatch
	}
	return RepairInvalidReferences
}
