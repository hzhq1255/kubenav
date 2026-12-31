package activation

import (
	"context"
	"path/filepath"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

// ErrEntryMissing 表示切换时所选 ID 已不在配置库中。
var ErrEntryMissing = environment.ErrEntryMissing

// Environment 是切换、实际生效配置读取及安全删除共用的能力。
type Environment interface {
	Current(string) (Current, error)
	Effective(string) (Current, error)
	ReadActive(context.Context, string) (kube.Active, *model.Entry, error)
	DefaultID() string
	SwitchDefault(SwitchTarget) (SwitchResult, error)
	OverridesDefault(env, target string, relative kube.RelativeReferences) bool
	PrepareSwitch(SwitchTarget) (bool, error)
	PlanRemoval(id, env string) (RemovalPlan, error)
}

type activationStore interface {
	Path(string) string
	IDForPath(string) string
	InTransaction(func(storage.Transaction) error) error
}

func New(home string, store activationStore) Environment { return newActivation(home, store) }

// NewNamespace 组装命名空间候选和切换能力；与 New 共用同一受管库和全局默认入口。
func NewNamespace(home string, store activationStore) Namespace { return newActivation(home, store) }

func newActivation(home string, store activationStore) activation {
	return activation{
		store: store, loader: kube.NewEffectiveLoader(),
		defaultConfig: filepath.Join(home, ".kube", "config"),
		guard:         filepath.Join(home, ".kswitch-default.guard"),
	}
}

// activation 管理全局默认入口以及调用方实际生效的配置。
type activation struct {
	copies               copyStore
	marker, env          string
	store                activationStore
	loader               kube.EffectiveLoader
	defaultConfig, guard string
}

func validatedEntry(ctx context.Context, tx storage.Transaction, id string) (model.Entry, kube.Details, bool, error) {
	entry, err := environment.Find(tx, id)
	if err != nil {
		return model.Entry{}, kube.Details{}, false, err
	}
	return environment.ReconcileContext(ctx, tx, entry)
}

// PrepareSwitch 在真正切换前接管条目，返回是否更新过摘要，供调用方提示。
func (w activation) PrepareSwitch(target SwitchTarget) (adopted bool, err error) {
	if scope, err := w.Scope(); err != nil || scope != "global" {
		return false, err
	}
	err = w.store.InTransaction(func(tx storage.Transaction) error {
		_, adopted, err = target.validate(tx)
		return err
	})
	return adopted, err
}

type SwitchResult struct {
	model.Entry
	RelativeReferences      kube.RelativeReferences
	ServerOrigin, Namespace string
	NamespaceImplicit       bool
}

// SwitchTarget 直接指定时只需 ID；经过选择器时必须保留用户看到的名称和文件摘要。
type SwitchTarget struct {
	ID           string
	name, digest string
	viewed       bool
}

func ViewedTarget(id, name, digest string) SwitchTarget {
	return SwitchTarget{ID: id, name: name, digest: digest, viewed: true}
}

func (t SwitchTarget) validate(tx storage.Transaction) (SwitchResult, bool, error) {
	entry, details, adopted, err := validatedEntry(context.Background(), tx, t.ID)
	if err == nil && t.viewed && (entry.Name != t.name || entry.Digest != t.digest) {
		return SwitchResult{}, adopted, errSwitchChanged
	}
	return SwitchResult{Entry: entry, RelativeReferences: details.RelativeReferences,
		ServerOrigin: kube.ServerOrigin(details.Server), Namespace: details.Namespace, NamespaceImplicit: details.NamespaceImplicit}, adopted, err
}

func (w activation) SwitchDefault(target SwitchTarget) (entry SwitchResult, err error) {
	if w.marker != "" {
		return w.changeCopy(target, "", nil)
	}
	err = w.defaultLock(func() error {
		commit := func(tx storage.Transaction) error {
			entry, _, err = target.validate(tx)
			if err != nil {
				return err
			}
			return replaceDefault(w.defaultPath(), w.store.Path(target.ID))
		}
		if w.env != "" && w.copies != nil {
			return w.copies.WithCopies(func(tx storage.Copies) error {
				if err := w.checkUnmarked(tx); err != nil {
					return err
				}
				return commit(tx)
			})
		}
		return w.store.InTransaction(commit)
	})
	return entry, err
}
