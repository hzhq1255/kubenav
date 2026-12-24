package activation

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/localfs"
	"github.com/hzhq1255/kubenav/internal/managed"
)

// ErrEntryMissing 表示切换时所选 ID 已不在配置库中。
var ErrEntryMissing = managed.ErrEntryMissing

// Environment 是切换、实际生效配置读取及安全删除共用的能力。
type Environment interface {
	Current(string) (Current, error)
	Effective(string) (Current, error)
	ReadActive(string) (kube.Active, *catalog.Entry, error)
	DefaultID() string
	SwitchDefault(string) (SwitchResult, error)
	SwitchViewed(id, digest string) (SwitchResult, error)
	OverridesDefault(env, target string, relative kube.RelativeReferences) bool
	PrepareSwitch(string) (bool, error)
	PlanRemoval(id, env string) (RemovalPlan, error)
}

type activationStore interface {
	Path(string) string
	IDForPath(string) string
	InTransaction(func(library.Transaction) error) error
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

func validatedEntry(tx library.Transaction, id string) (catalog.Entry, kube.Details, error) {
	entry, err := managed.Find(tx, id)
	if err != nil {
		return catalog.Entry{}, kube.Details{}, err
	}
	updated, details, _, err := managed.Reconcile(tx, entry)
	return updated, details, err
}

// PrepareSwitch 在真正切换前接管条目，返回是否更新过摘要，供调用方提示。
func (w activation) PrepareSwitch(id string) (adopted bool, err error) {
	if scope, err := w.Scope(); err != nil || scope != "global" {
		return false, err
	}
	err = w.store.InTransaction(func(tx library.Transaction) error {
		entry, err := managed.Find(tx, id)
		if err != nil {
			return err
		}
		_, _, adopted, err = managed.Reconcile(tx, entry)
		return err
	})
	return adopted, err
}

type SwitchResult struct {
	catalog.Entry
	RelativeReferences kube.RelativeReferences
}

type switchTarget struct {
	id           string
	viewedDigest *string
}

func (t switchTarget) validate(tx library.Transaction) (SwitchResult, error) {
	entry, details, err := validatedEntry(tx, t.id)
	if err == nil && t.viewedDigest != nil && entry.Digest != *t.viewedDigest {
		return SwitchResult{}, errors.New("switch target changed; select it again")
	}
	return SwitchResult{Entry: entry, RelativeReferences: details.RelativeReferences}, err
}

func (w activation) SwitchDefault(id string) (SwitchResult, error) {
	return w.switchDefault(switchTarget{id: id})
}

func (w activation) SwitchViewed(id, digest string) (SwitchResult, error) {
	return w.switchDefault(switchTarget{id: id, viewedDigest: &digest})
}

func (w activation) switchDefault(target switchTarget) (entry SwitchResult, err error) {
	if w.marker != "" {
		entry.Entry, err = w.changeCopy(target, "", nil)
		return entry, err
	}
	err = w.defaultLock(func() error {
		commit := func(tx library.Transaction) error {
			entry, err = target.validate(tx)
			if err != nil {
				return err
			}
			return replaceDefault(w.defaultPath(), w.store.Path(target.id))
		}
		if w.env != "" && w.copies != nil {
			return w.copies.WithCopies(func(tx library.Copies) error {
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
	id, err := library.NewID()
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
func (w activation) ReadActive(env string) (active kube.Active, managed *catalog.Entry, err error) {
	state, err := w.effective(env, false)
	// 副本可能早于来源的最近一次刷新，不能将副本探测结果写回新凭据。
	if state.Scope == "session" || state.Scope == "run" {
		state.Managed = nil
	}
	return state.active, state.Managed, err
}

type effectiveState struct {
	active          kube.Active
	entryErr        error
	Scope           string
	Managed, Global *catalog.Entry
}

func (w activation) effective(env string, includeGlobal bool) (state effectiveState, err error) {
	state.Scope = "global"
	if env != "" {
		state.Scope = "environment"
	}
	err = w.defaultLock(func() error {
		var globalID string
		if includeGlobal {
			globalID = w.DefaultID()
		}
		read := func(tx library.Transaction, copyID string) error {
			state.active, err = w.loader.Current(w.defaultPath(), env)
			if err != nil {
				return err
			}
			if copyID == "" {
				// 实际配置可读但不能认领时，current 仍展示该配置。
				state.Managed, state.entryErr = w.activeEntry(tx, state.active)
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
			return w.copies.WithCopies(func(tx library.Copies) error {
				l, _, e := w.bound(tx)
				if e != nil {
					return read(tx, "")
				}
				state.Scope = l.Scope
				return read(tx, l.EntryID)
			})
		}
		if globalID == "" && !w.usesLibrary(env) {
			state.active, err = w.loader.Current(w.defaultPath(), env)
			state.entryErr = errNotManaged
			return err
		}
		return w.store.InTransaction(func(tx library.Transaction) error { return read(tx, "") })
	})
	return state, err
}

func (w activation) usesLibrary(env string) bool {
	if env == "" {
		return w.DefaultID() != ""
	}
	for _, source := range filepath.SplitList(env) {
		if source != "" && w.managedOrigin(source) != "" {
			return true
		}
	}
	return false
}

var errNotManaged = errors.New("current kubeconfig is not a managed entry; switch to a managed entry first")

func (w activation) activeEntry(tx library.Transaction, active kube.Active) (*catalog.Entry, error) {
	if len(active.Origins) == 0 {
		return nil, errNotManaged
	}
	id := w.managedOrigin(active.Origins[0])
	if id == "" {
		return nil, errNotManaged
	}
	for _, origin := range active.Origins[1:] {
		if w.managedOrigin(origin) != id {
			return nil, errNotManaged
		}
	}
	item, _, err := validatedEntry(tx, id)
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
	Managed                                  *catalog.Entry
	Global                                   *catalog.Entry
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
	state, err := w.effective(env, includeGlobal)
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
	return library.Lock(w.guard, fn)
}
