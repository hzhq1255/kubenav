package activation

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

// 在同一个快照中读取实际生效的配置并识别所属条目。
// 全局锁防止软链接切换，库锁保证 client-go 读取受管路径前完成事务恢复。
func (w activation) ReadActive(ctx context.Context, env string) (active kube.Active, managed *model.Entry, err error) {
	state, err := w.effective(ctx, env, effectiveOnly)
	// 副本可能早于来源的最近一次刷新，不能将副本探测结果写回新凭据。
	if state.Scope == "session" || state.Scope == "run" {
		state.Managed = nil
	} else if err == nil && !errors.Is(state.entryErr, errNotManaged) {
		err = state.entryErr
	}
	return state.active, state.Managed, err
}

type effectiveState struct {
	active          kube.Active
	entryErr        error
	Scope           string
	Managed, Global *model.Entry
}

type effectiveMode uint8

const (
	effectiveOnly effectiveMode = iota
	withGlobal
	forNamespaceSelection
)

func (w activation) effective(ctx context.Context, env string, mode effectiveMode) (state effectiveState, err error) {
	state.Scope = "global"
	if env != "" {
		state.Scope = "environment"
	}
	err = w.defaultLock(func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var globalID string
		if mode == withGlobal {
			globalID = w.DefaultID()
		}
		origins := w.managedOrigins(env)
		read := func(tx storage.Transaction, copyID string) error {
			state.active, err = w.loader.CurrentBound(w.defaultPath(), env, origins)
			if err != nil {
				return err
			}
			if copyID == "" {
				// 实际配置可读但不能认领时，current 仍展示该配置。
				state.Managed, state.entryErr = w.activeEntry(ctx, tx, state.active, origins)
				if mode == forNamespaceSelection && state.entryErr == nil {
					// 外部编辑器不受库锁约束。用目标摘要读取原件，确保查询与提交绑定同一配置。
					data, err := tx.Read(*state.Managed)
					if err != nil {
						return err
					}
					if !state.active.MatchesManaged(data) {
						return errNamespaceChanged
					}
				}
			}
			if globalID == "" && copyID == "" {
				return nil
			}
			entries, err := tx.List()
			if err != nil {
				return err
			}
			for _, item := range entries {
				if item.ID == globalID {
					state.Global = &item
				}
				if item.ID == copyID {
					state.Managed = &item
				}
			}
			return nil
		}
		if w.marker != "" && env == w.env {
			return w.copies.WithCopies(func(tx storage.Copies) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				l, _, e := w.bound(tx)
				if e != nil {
					return read(tx, "")
				}
				state.Scope = l.Scope
				return read(tx, l.EntryID)
			})
		}
		if globalID == "" && len(origins) == 0 {
			state.active, err = w.loader.Current(w.defaultPath(), env)
			state.entryErr = errNotManaged
			return err
		}
		return w.store.InTransaction(func(tx storage.Transaction) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return read(tx, "")
		})
	})
	return state, err
}

// 加载前记录各入口对应的条目，不能在加载后仅凭可变软链接认领。
func (w activation) managedOrigins(env string) map[string]string {
	paths := filepath.SplitList(env)
	if env == "" {
		paths = []string{w.defaultPath()}
	}
	targets := make(map[string]string)
	for _, source := range paths {
		if target := resolvedPath(source); w.store.IDForPath(target) != "" {
			targets[source] = target
		}
	}
	return targets
}

var errNotManaged = errors.New("current kubeconfig is not a managed entry; switch to a managed entry first")

// ErrSourceChanged 表示加载期间受管入口的实际指向已变化。
var ErrSourceChanged = errors.New("effective kubeconfig source changed while loading; retry")

func (w activation) activeEntry(ctx context.Context, tx storage.Transaction, active kube.Active, origins map[string]string) (*model.Entry, error) {
	if len(active.Origins) == 0 {
		return nil, errNotManaged
	}
	// 即使 context 来自库外，也要先复核实际使用的集群和用户入口。
	for _, origin := range active.Origins {
		if origins[origin] != "" && resolvedPath(origin) != origins[origin] {
			return nil, ErrSourceChanged
		}
	}
	target := origins[active.Origins[0]]
	for _, origin := range active.Origins {
		if target == "" || origins[origin] != target {
			return nil, errNotManaged
		}
	}
	item, _, _, err := validatedEntry(ctx, tx, w.store.IDForPath(target))
	if err != nil {
		return nil, err
	}
	if active.Details.Context != item.Context {
		return nil, errors.New("managed entry context does not match the active config; re-import or switch to another entry")
	}
	return &item, nil
}

type Current struct {
	Scope                                    string
	Details                                  kube.Details
	Sources                                  []string
	ContextSource, ClusterSource, UserSource string
	Managed                                  *model.Entry
	Global                                   *model.Entry
}

func (c Current) GlobalID() string {
	if c.Global == nil {
		return ""
	}
	return c.Global.ID
}

func (w activation) Current(env string) (Current, error) {
	return w.current(env, true)
}

// Effective 只查询当前配置，外部路径不因无关全局默认而打开或迁移库。
func (w activation) Effective(env string) (Current, error) {
	return w.current(env, false)
}

func (w activation) current(env string, includeGlobal bool) (Current, error) {
	mode := effectiveOnly
	if includeGlobal {
		mode = withGlobal
	}
	state, err := w.effective(context.Background(), env, mode)
	if err != nil {
		return Current{}, err
	}
	active := state.active
	result := Current{
		Details: active.Details, Sources: active.Sources, Managed: state.Managed, Global: state.Global, Scope: state.Scope,
		ContextSource: active.Origins[0], ClusterSource: active.Origins[1],
	}
	if len(active.Origins) > 2 {
		result.UserSource = active.Origins[2]
	}
	return result, nil
}
