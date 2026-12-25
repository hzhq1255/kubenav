package probe

import (
	"context"
	"errors"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/managed"
)

// ErrConfigChanged 表示探测结果与当前配置不再匹配，不能保存历史。
var ErrConfigChanged = errors.New("config changed during probe; result not saved")

type Observation interface {
	ProbeCurrent(ctx context.Context, env string, timeout time.Duration) (ProbeResult, error)
	ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error)
}

type ProbeResult struct {
	ID, Name string
	kube.Result
}

// FailureReason 返回已完成探测的失败分类。空串表示通过，身份未获确认不等于认证失败。
func FailureReason(result kube.Result) string {
	if result.Status != kube.Available {
		return result.Status
	}
	if result.Identity == kube.Authentication {
		return result.Identity
	}
	return ""
}

type store interface {
	Path(string) string
	InTransaction(func(library.Transaction) error) error
}

type activeReader interface {
	ReadActive(ctx context.Context, env string) (kube.Active, *catalog.Entry, error)
}

type observation struct {
	store  store
	active activeReader
	prober kube.Prober
}

func New(store store, active activeReader) Observation {
	return observation{store: store, active: active, prober: kube.NewProber()}
}

func (o observation) ProbeCurrent(ctx context.Context, env string, timeout time.Duration) (ProbeResult, error) {
	if err := ctx.Err(); err != nil {
		return ProbeResult{}, err
	}
	active, entry, err := o.active.ReadActive(ctx, env)
	if err != nil {
		return ProbeResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return ProbeResult{}, err
	}
	result := ProbeResult{Name: active.Details.Context, Result: o.prober.Probe(ctx, active.Config, timeout)}
	if result.Status == "" {
		return ProbeResult{}, ctx.Err()
	}
	if entry == nil {
		return result, nil
	}
	result.ID, result.Name = entry.ID, entry.Name
	return result, o.saveProbe(ctx, *entry, result.Result, &active)
}

func (o observation) ProbeEntry(ctx context.Context, id string, timeout time.Duration) (kube.Result, error) {
	if err := ctx.Err(); err != nil {
		return kube.Result{}, err
	}
	var selected catalog.Entry
	var contents []byte
	err := o.store.InTransaction(func(tx library.Transaction) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		selected, err = managed.Find(tx, id)
		if err == nil {
			selected, _, _, err = managed.ReconcileContext(ctx, tx, selected)
		}
		if err == nil {
			contents, err = tx.Read(selected)
		}
		return err
	})
	if err != nil {
		return kube.Result{}, err
	}
	config, err := kube.ParseManagedAt(contents, selected.Context, o.store.Path(selected.ID))
	if err != nil {
		return kube.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return kube.Result{}, err
	}
	result := o.prober.Probe(ctx, config, timeout)
	if result.Status == "" {
		return kube.Result{}, ctx.Err()
	}
	return result, o.saveProbe(ctx, selected, result, nil)
}

func (o observation) saveProbe(ctx context.Context, selected catalog.Entry, result kube.Result, active *kube.Active) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return o.store.InTransaction(func(tx library.Transaction) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		fresh, err := managed.Find(tx, selected.ID)
		if err != nil {
			return err
		}
		if fresh.Digest != selected.Digest {
			return ErrConfigChanged
		}
		// 外部工具可能绕过库锁改写文件，目录摘要尚未变化。
		data, err := tx.Read(fresh)
		if err != nil {
			return err
		}
		// 生效配置加载与条目认领之间也可能发生外改，认领时的摘要未必对应请求。
		if active != nil && !active.MatchesManaged(data) {
			return ErrConfigChanged
		}
		outcome := catalog.ProbePassed
		if FailureReason(result) != "" {
			outcome = catalog.ProbeFailed
		}
		fresh.Probe = catalog.Probe{
			Time: time.Now().UTC(), Status: result.Status, Version: result.Version, Outcome: outcome,
		}
		// 进入发布后以事务结果为准；迟到的取消不能改变提交结果。
		if err := ctx.Err(); err != nil {
			return err
		}
		return tx.Apply([]library.Change{{Entry: fresh}})
	})
}
