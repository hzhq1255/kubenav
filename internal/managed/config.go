// Package managed 定义跨用例共用的受管条目读取、校验和摘要接管。
package managed

import (
	"context"
	"errors"
	"fmt"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
)

var ErrEntryMissing = errors.New("selected entry no longer exists")

type entryLister interface {
	List() ([]catalog.Entry, error)
}

func Find(tx entryLister, id string) (catalog.Entry, error) {
	entries, err := tx.List()
	if err != nil {
		return catalog.Entry{}, err
	}
	for _, entry := range entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return catalog.Entry{}, ErrEntryMissing
}

type reconciler interface {
	ReadCurrent(catalog.Entry) ([]byte, error)
	Apply([]library.Change) error
}

// InspectCurrent 读取磁盘上的当前内容并校验，不更新目录摘要。
// 供列表、详情等只读视图展示外部修改后的实际配置。
func InspectCurrent(tx interface {
	ReadCurrent(catalog.Entry) ([]byte, error)
}, entry catalog.Entry) (kube.Details, string, error) {
	data, err := tx.ReadCurrent(entry)
	if err != nil {
		return kube.Details{}, "", err
	}
	details, err := kube.InspectManaged(data, entry.Context)
	return details, library.Digest(data), err
}

// Reconcile 以磁盘上的当前文件为准读取条目。
// 摘要不一致但配置仍是合法单 context 时，静默把目录摘要更新为当前内容并返回 adopted=true。
// 只有文件无法解析、context 不匹配或引用失效时才返回错误；错误描述的是配置问题，而不是“外部修改”。
func Reconcile(tx reconciler, entry catalog.Entry) (catalog.Entry, kube.Details, bool, error) {
	return ReconcileContext(context.Background(), tx, entry)
}

// ReconcileContext 在接管发布前响应取消，进入 Apply 后以事务结果为准。
func ReconcileContext(ctx context.Context, tx reconciler, entry catalog.Entry) (catalog.Entry, kube.Details, bool, error) {
	data, err := tx.ReadCurrent(entry)
	if err != nil {
		return entry, kube.Details{}, false, err
	}
	details, err := kube.InspectManaged(data, entry.Context)
	if err != nil {
		return entry, kube.Details{}, false, fmt.Errorf("managed entry is no longer a valid kubeconfig: %w", err)
	}
	digest := library.Digest(data)
	if digest == entry.Digest {
		return entry, details, false, nil
	}
	updated := entry
	updated.Digest = digest
	// 保留服务历史，旧配置的整体结论不再适用。
	updated.Probe.Outcome = catalog.ProbeUnknown
	if err := ctx.Err(); err != nil {
		return entry, kube.Details{}, false, err
	}
	if err := tx.Apply([]library.Change{{Entry: updated, Adopt: true}}); err != nil {
		return entry, kube.Details{}, false, err
	}
	return updated, details, true, nil
}
