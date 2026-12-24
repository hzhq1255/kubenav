package directory

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/managed"
)

// Directory 集中列表、详情与管理信息编辑使用的目录操作。
type Directory interface {
	Entries() ([]catalog.Entry, error)
	Catalog() ([]Item, error)
	Item(id string) (Item, error)
	ConfigPath(id string) string
	Edit(original catalog.Entry, updated catalog.Metadata) error
}

type entryStore interface {
	Path(string) string
	InTransaction(func(library.Transaction) error) error
}

type directory struct{ store entryStore }

func New(store entryStore) Directory { return directory{store: store} }

type Item struct {
	catalog.Entry
	ViewedDigest                     string // 与展示内容来自同一次读取，可能不同于目录摘要。
	Server, Cluster, User, Namespace string
	Dependencies                     []string
	ConfigProblem                    error
	NamespaceImplicit                bool
}

// Status 保留既有列表和筛选的优先级；历史观测仍在 Entry.Probe。
func (item Item) Status() string {
	if item.ConfigProblem != nil {
		return kube.Invalid
	}
	if item.Probe.Status == "" {
		return "not probed"
	}
	return item.Probe.Status
}

// Availability 仅供人读列表展示，筛选仍使用 Status 的服务状态。
func (item Item) Availability(now time.Time) catalog.ProbeOutcome {
	if item.ConfigProblem != nil {
		return catalog.ProbeFailed
	}
	// 列表不接管外改，旧探测结论只适用于原配置。
	if item.ViewedDigest != item.Digest {
		return catalog.ProbeUnknown
	}
	probe := item.Probe
	age := now.Sub(probe.Time)
	if probe.Time.IsZero() || age < 0 || age >= 24*time.Hour {
		return catalog.ProbeUnknown
	}
	return probe.Outcome
}

func (w directory) ConfigPath(id string) string { return w.store.Path(id) }

func (w directory) Entries() (entries []catalog.Entry, err error) {
	err = w.store.InTransaction(func(tx library.Transaction) error {
		entries, err = tx.List()
		return err
	})
	return entries, err
}

func (w directory) Catalog() (items []Item, err error) {
	err = w.store.InTransaction(func(tx library.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		for _, entry := range entries {
			items = append(items, describeEntry(tx, entry))
		}
		sort.SliceStable(items, func(i, j int) bool {
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
		return nil
	})
	return items, err
}

func (w directory) Item(id string) (item Item, err error) {
	err = w.store.InTransaction(func(tx library.Transaction) error {
		entry, err := managed.Find(tx, id)
		if err != nil {
			return err
		}
		item = describeEntry(tx, entry)
		return nil
	})
	return item, err
}

func describeEntry(tx library.Transaction, entry catalog.Entry) Item {
	details, digest, problem := managed.InspectCurrent(tx, entry)
	return Item{
		ViewedDigest: digest,
		Entry:        entry, Server: details.Server, Cluster: details.Cluster, User: details.User,
		Namespace: details.Namespace, Dependencies: details.Dependencies, ConfigProblem: problem,
		NamespaceImplicit: details.NamespaceImplicit,
	}
}

// Filter 描述列表的筛选条件。所有非零条件按 AND 组合。
type Filter struct {
	Query, Group, Status, Namespace, Context string
	Tags                                     []string
}

func (f Filter) Apply(items []Item) []Item {
	words := strings.Fields(f.Query)
	return slices.DeleteFunc(slices.Clone(items), func(item Item) bool {
		if (f.Group != "" && !strings.EqualFold(f.Group, item.Group)) ||
			(f.Status != "" && !strings.EqualFold(f.Status, item.Status())) ||
			(f.Namespace != "" && !strings.EqualFold(f.Namespace, item.Namespace)) ||
			(f.Context != "" && !strings.EqualFold(f.Context, item.Context)) {
			return true
		}
		for _, tag := range f.Tags {
			if tag == "" {
				continue
			}
			if !slices.ContainsFunc(item.Tags, func(value string) bool { return strings.EqualFold(value, tag) }) {
				return true
			}
		}
		return !item.Entry.Matches(words)
	})
}

func Candidates(items []Item, query string) []Item {
	if query == "" {
		return items
	}
	var exact []Item
	for _, item := range items {
		if item.ID == query {
			return []Item{item}
		}
		if strings.EqualFold(item.Name, query) {
			exact = append(exact, item)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return Filter{Query: query}.Apply(items)
}

func (w directory) Edit(original catalog.Entry, updated catalog.Metadata) error {
	if err := updated.Validate(); err != nil {
		return err
	}
	return w.store.InTransaction(func(tx library.Transaction) error {
		current, err := managed.Find(tx, original.ID)
		if err != nil {
			return err
		}
		if !current.SameMetadata(original) {
			return errors.New("management info changed after selection; re-run edit")
		}
		current.SetMetadata(updated)
		return tx.Apply([]library.Change{{Entry: current}})
	})
}
