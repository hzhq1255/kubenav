package activation

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

type copyStore interface {
	WithCopies(func(library.Copies) error) error
}

type Runtime interface {
	Environment
	Namespace
	WithDefaultLock(func() error) error
	DefaultReferences(id string) (bool, error)
	Scope() (string, error)
	Open(scope, id, namespace string) (library.Lease, error)
	Close(library.Lease) error
	Attach(library.Lease, int) error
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

func (w activation) bound(tx library.Copies) (library.Lease, []byte, error) {
	l, data, err := tx.ReadCopy(w.marker, w.env)
	if err != nil || syscall.Kill(l.Owner, 0) != nil {
		return library.Lease{}, nil, errConflict
	}
	if l.Edited {
		if _, err := kube.InspectManaged(data, ""); err != nil {
			return library.Lease{}, nil, errConflict
		}
	}
	return l, data, nil
}

// 标记可能被启动脚本过滤。已登记的副本不能当作普通外部配置切换全局。
func (w activation) checkUnmarked(tx library.Copies) error {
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
	err := w.copies.WithCopies(func(tx library.Copies) error {
		l, _, err := w.bound(tx)
		scope = l.Scope
		return err
	})
	return scope, err
}

func copyConfig(data []byte, base, namespace string) ([]byte, error) {
	config, d, err := kube.ParseManaged(data, "")
	if err != nil {
		return nil, err
	}
	if namespace != "" {
		if err := kube.ValidateNamespace(namespace); err != nil {
			return nil, err
		}
		config.Contexts[d.Context].Namespace = namespace
	}
	resolveCopyPaths(config, base)
	out, err := clientcmd.Write(*config)
	if err != nil || len(out) > kube.MaxConfigBytes {
		return nil, errors.New("cannot serialize managed kubeconfig")
	}
	return out, nil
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

func (w activation) Open(scope, id, namespace string) (lease library.Lease, err error) {
	if scope == "session" && w.marker != "" {
		parent, err := w.Scope()
		if err != nil {
			return lease, err
		}
		if parent == "run" {
			return lease, errors.New("cannot start shell inside run")
		}
		_, err = w.changeCopy(switchTarget{id: id}, namespace, nil)
		return lease, err
	}
	err = w.copies.WithCopies(func(tx library.Copies) error {
		if w.marker != "" {
			_, _, err := w.bound(tx)
			if err != nil {
				return err
			}
		} else if err := w.checkUnmarked(tx); err != nil {
			return err
		}
		entry, _, err := validatedEntry(context.Background(), tx, id)
		if err != nil {
			return err
		}
		data, err := tx.Read(entry)
		if err != nil {
			return err
		}
		data, err = copyConfig(data, filepath.Dir(w.store.Path(id)), namespace)
		if err != nil {
			return err
		}
		lease, err = tx.CreateCopy(scope, id, data)
		return err
	})
	return lease, err
}

func (w activation) Attach(l library.Lease, pid int) error {
	return w.copies.WithCopies(func(tx library.Copies) error { return tx.SetCopyOwner(l, pid) })
}

func (w activation) Close(l library.Lease) error {
	return w.copies.WithCopies(func(tx library.Copies) error { return tx.CloseCopy(l) })
}

func (w activation) changeCopy(target switchTarget, namespace string, expected *NamespaceTarget) (entry catalog.Entry, err error) {
	err = w.copies.WithCopies(func(tx library.Copies) error {
		l, data, err := w.bound(tx)
		if err != nil {
			return err
		}
		if expected != nil && *expected != (NamespaceTarget{l.EntryID, library.Digest(data)}) {
			return errNamespaceChanged
		}
		base := filepath.Dir(l.Path)
		if target.id != "" {
			selected, err := target.validate(tx)
			if err != nil {
				return err
			}
			entry = selected.Entry
			data, err = tx.Read(entry)
			if err != nil {
				return err
			}
			l.EntryID = target.id
			base = filepath.Dir(w.store.Path(target.id))
		} else {
			entries, err := tx.List()
			if err != nil {
				return err
			}
			for _, e := range entries {
				if e.ID == l.EntryID {
					entry = e
					break
				}
			}
			if entry.ID == "" {
				entry.Name = l.Scope
			}
		}
		data, err = copyConfig(data, base, namespace)
		if err != nil {
			return err
		}
		return tx.ReplaceCopy(l, data)
	})
	return entry, err
}
