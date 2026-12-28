package activation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/localfs"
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
	RelativeReferences kube.RelativeReferences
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
		return SwitchResult{}, adopted, errors.New("switch target changed; select it again")
	}
	return SwitchResult{Entry: entry, RelativeReferences: details.RelativeReferences}, adopted, err
}

func (w activation) SwitchDefault(target SwitchTarget) (entry SwitchResult, err error) {
	if w.marker != "" {
		entry.Entry, err = w.changeCopy(target, "", nil)
		return entry, err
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

func replaceDefault(path, target string) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		// 原子创建软链接；如果其他进程在 Lstat 之后创建了文件，不会覆盖它。
		if err := os.Symlink(target, path); err != nil {
			return err
		}
		return syncDefault(path)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return errors.New("default kubeconfig is not a symlink; preserve or move it yourself before switching")
	}
	if samePath(path, target) {
		return syncDefault(path)
	}
	id, err := storage.NewID()
	if err != nil {
		return err
	}
	link := filepath.Join(parent, ".kswitch-link-"+id)
	if err := os.Symlink(target, link); err != nil {
		return err
	}
	defer os.Remove(link)
	info, err = os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return errors.New("default kubeconfig changed to a non-symlink; refusing to overwrite")
	}
	if err := os.Rename(link, path); err != nil {
		return err
	}
	return syncDefault(path)
}

// 删除旧的全局目标前，先持久化默认软链接及 .kube 目录项。
// 即使 .kube 不存在，也要同步 HOME。
func syncDefault(path string) error {
	parent := filepath.Dir(path)
	if err := localfs.SyncDirectory(parent); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return localfs.SyncDirectory(filepath.Dir(parent))
}

func resolvedPath(path string) string {
	if path == "" {
		return ""
	}
	// 先解析软链接，再转绝对路径。filepath.Abs 会提前消去 symlink/..，
	// 而 client-go 打开原路径时由操作系统逐段解析。
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		absolute, _ := filepath.Abs(resolved)
		return absolute
	}
	if target, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(target) {
			prefix, _ := filepath.Split(path)
			target = prefix + target
		}
		path = target
	}
	parent, base := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		absolute, _ := filepath.Abs(filepath.Join(resolved, base))
		return absolute
	}
	return ""
}

func samePath(first, second string) bool {
	origin := resolvedPath(first)
	return origin != "" && origin == resolvedPath(second)
}

func (w activation) managedOrigin(path string) string {
	return w.store.IDForPath(resolvedPath(path))
}

func (w activation) DefaultID() string { return w.managedOrigin(w.defaultPath()) }

// DefaultReferences 在默认锁和库锁内检查刷新替换的目录项。独立硬链接会保留旧内容，
// 即使它当前与受管文件共用 inode，刷新也不会影响它。
func (w activation) DefaultReferences(id string) (bool, error) {
	path, target := w.defaultPath(), w.store.Path(id)
	// 刷新目标已经验证存在，缺失或悬空的默认入口不会引用它。
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	dir, err := os.Stat(filepath.Dir(resolved))
	if err != nil {
		return false, err
	}
	managedDir, err := os.Stat(filepath.Dir(target))
	if err != nil {
		return false, err
	}
	name, managedName := filepath.Base(resolved), filepath.Base(target)
	if !os.SameFile(dir, managedDir) || !strings.EqualFold(name, managedName) {
		return false, nil
	}
	if name == managedName {
		return true, nil
	}
	// 两种拼写都可打开时，区分大小写的卷上仍可能存在两个仅大小写不同的硬链接。
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		return false, err
	}
	var matches int
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), managedName) {
			matches++
		}
	}
	if matches == 0 {
		return false, os.ErrNotExist
	}
	return matches == 1, nil
}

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

func (w activation) activeEntry(ctx context.Context, tx storage.Transaction, active kube.Active, origins map[string]string) (*model.Entry, error) {
	if len(active.Origins) == 0 {
		return nil, errNotManaged
	}
	// 即使 context 来自库外，也要先复核实际使用的集群和用户入口。
	for _, origin := range active.Origins {
		if origins[origin] != "" && resolvedPath(origin) != origins[origin] {
			return nil, errors.New("effective kubeconfig source changed while loading; retry")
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

func (w activation) defaultPath() string { return w.defaultConfig }

func (w activation) defaultLock(fn func() error) error {
	// 全局锁不使用库锁的 .lock 后缀，避免路径重合。
	return storage.Lock(w.guard, fn)
}
