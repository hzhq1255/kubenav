package activation

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

type copyStore interface {
	WithCopies(func(storage.Copies) error) error
}

// SessionCopy 保留创建副本时的显示名称和实际写入的命名空间，空值表示隐式 default。
type SessionCopy struct {
	storage.Lease
	Name, Namespace string
}

type Runtime interface {
	Environment
	Namespace
	WithDefaultLock(func() error) error
	DefaultReferences(id string) (bool, error)
	Scope() (string, error)
	Open(scope string, target SwitchTarget, namespace string) (SessionCopy, error)
	Close(SessionCopy) error
	Attach(SessionCopy, int) error
}

// WithDefaultLock 供刷新在库事务期间固定全局默认入口。回调内只能按默认锁、库锁的顺序加锁。
func (w activation) WithDefaultLock(fn func() error) error { return w.defaultLock(fn) }

func NewRuntime(home string, store interface {
	activationStore
	copyStore
}, marker, env string) Runtime {
	w := newActivation(home, store)
	w.copies, w.marker, w.env = store, marker, env
	return w
}

var errConflict = errors.New("session marker and KUBECONFIG do not match; no changes made; exit the session and retry")

func (w activation) bound(tx storage.Copies) (storage.Lease, []byte, error) {
	l, data, err := tx.ReadCopy(w.marker, w.env)
	if err != nil || syscall.Kill(l.Owner, 0) != nil {
		return storage.Lease{}, nil, errConflict
	}
	if l.Edited {
		if _, err := kube.InspectManaged(data, ""); err != nil {
			return storage.Lease{}, nil, errConflict
		}
	}
	return l, data, nil
}

// 标记可能被启动脚本过滤。已登记的副本不能当作普通外部配置切换全局。
func (w activation) checkUnmarked(tx storage.Copies) error {
	if w.env == "" {
		return nil
	}
	conflict, err := tx.ReferencesCopy(filepath.SplitList(w.env))
	if err != nil {
		return err
	}
	if conflict {
		return errConflict
	}
	return nil
}

func (w activation) Scope() (string, error) {
	if w.marker == "" {
		if w.env != "" && w.copies != nil {
			if err := w.copies.WithCopies(w.checkUnmarked); err != nil {
				return "", err
			}
		}
		return "global", nil
	}
	var scope string
	err := w.copies.WithCopies(func(tx storage.Copies) error {
		l, _, err := w.bound(tx)
		scope = l.Scope
		return err
	})
	return scope, err
}

func copyConfig(data []byte, base, namespace string) ([]byte, string, error) {
	config, d, err := kube.ParseManaged(data, "")
	if err != nil {
		return nil, "", err
	}
	current := config.Contexts[d.Context]
	if namespace != "" {
		if err := kube.ValidateNamespace(namespace); err != nil {
			return nil, "", err
		}
		current.Namespace = namespace
	}
	resolveCopyPaths(config, base)
	out, err := clientcmd.Write(*config)
	if err != nil || len(out) > kube.MaxConfigBytes {
		return nil, "", errSerializeManaged
	}
	return out, current.Namespace, nil
}

func resolveCopyPaths(config *api.Config, base string) {
	resolve := func(path *string) {
		if *path != "" && !filepath.IsAbs(*path) {
			*path = base + string(filepath.Separator) + *path
		}
	}
	for _, c := range config.Clusters {
		resolve(&c.CertificateAuthority)
	}
	for _, u := range config.AuthInfos {
		resolve(&u.ClientCertificate)
		resolve(&u.ClientKey)
		resolve(&u.TokenFile)
		if u.Exec != nil && strings.Contains(u.Exec.Command, "/") {
			resolve(&u.Exec.Command)
		}
	}
}

func (w activation) Open(scope string, target SwitchTarget, namespace string) (session SessionCopy, err error) {
	if scope == "session" && w.marker != "" {
		parent, err := w.Scope()
		if err != nil {
			return session, err
		}
		if parent == "run" {
			return session, errNestedShell
		}
		_, err = w.changeCopy(target, namespace, nil)
		return session, err
	}
	err = w.copies.WithCopies(func(tx storage.Copies) error {
		if w.marker != "" {
			_, _, err := w.bound(tx)
			if err != nil {
				return err
			}
		} else if err := w.checkUnmarked(tx); err != nil {
			return err
		}
		selected, _, err := target.validate(tx)
		if err != nil {
			return err
		}
		data, err := tx.Read(selected.Entry)
		if err != nil {
			return err
		}
		data, session.Namespace, err = copyConfig(data, filepath.Dir(w.store.Path(selected.ID)), namespace)
		if err != nil {
			return err
		}
		session.Name = selected.Name
		session.Lease, err = tx.CreateCopy(scope, selected.ID, data)
		return err
	})
	return session, err
}

func (w activation) Attach(l SessionCopy, pid int) error {
	return w.copies.WithCopies(func(tx storage.Copies) error { return tx.SetCopyOwner(l.Lease, pid) })
}

func (w activation) Close(l SessionCopy) error {
	return w.copies.WithCopies(func(tx storage.Copies) error { return tx.CloseCopy(l.Lease) })
}

func (w activation) changeCopy(target SwitchTarget, namespace string, expected *NamespaceTarget) (entry SwitchResult, err error) {
	err = w.copies.WithCopies(func(tx storage.Copies) error {
		l, data, err := w.bound(tx)
		if err != nil {
			return err
		}
		if expected != nil && *expected != (NamespaceTarget{l.EntryID, storage.Digest(data)}) {
			return errNamespaceChanged
		}
		base := filepath.Dir(l.Path)
		if target.ID != "" {
			selected, _, err := target.validate(tx)
			if err != nil {
				return err
			}
			entry = selected
			data, err = tx.Read(entry.Entry)
			if err != nil {
				return err
			}
			l.EntryID = target.ID
			base = filepath.Dir(w.store.Path(target.ID))
		} else {
			entries, err := tx.List()
			if err != nil {
				return err
			}
			for _, e := range entries {
				if e.ID == l.EntryID {
					entry.Entry = e
					break
				}
			}
			if entry.ID == "" {
				entry.Name = l.Scope
			}
			// 先复核副本快照，再判断同名，避免把隐式 default 写成显式值。
			details, err := kube.InspectManaged(data, "")
			if err != nil {
				return err
			}
			if details.Namespace == namespace {
				entry.Namespace, entry.NamespaceImplicit = namespace, details.NamespaceImplicit
				return nil
			}
		}
		data, _, err = copyConfig(data, base, namespace)
		if err != nil {
			return err
		}
		if namespace != "" {
			entry.Namespace, entry.NamespaceImplicit = namespace, false
		}
		return tx.ReplaceCopy(l, data)
	})
	return entry, err
}
