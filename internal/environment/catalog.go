package environment

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

// Directory 集中列表、详情与管理信息编辑使用的目录操作。
type Directory interface {
	Entries() ([]model.Entry, error)
	Catalog() ([]Item, error)
	Item(id string) (Item, error)
	ConfigPath(id string) string
	Edit(original model.Entry, updated model.Metadata) error
	EditBatch(changes []MetadataChange) error
}

type entryStore interface {
	Path(string) string
	InTransaction(func(storage.Transaction) error) error
}

type directory struct{ store entryStore }

func New(store entryStore) Directory { return directory{store: store} }

type Item struct {
	model.Entry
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
func (item Item) Availability(now time.Time) model.ProbeOutcome {
	if item.ConfigProblem != nil {
		return model.ProbeFailed
	}
	// 列表不接管外改，旧探测结论只适用于原配置。
	if item.ViewedDigest != item.Digest {
		return model.ProbeUnknown
	}
	probe := item.Probe
	age := now.Sub(probe.Time)
	if probe.Time.IsZero() || age < 0 || age >= 24*time.Hour {
		return model.ProbeUnknown
	}
	return probe.Outcome
}

func (w directory) ConfigPath(id string) string { return w.store.Path(id) }

func (w directory) Entries() (entries []model.Entry, err error) {
	err = w.store.InTransaction(func(tx storage.Transaction) error {
		entries, err = tx.List()
		return err
	})
	return entries, err
}

func (w directory) Catalog() (items []Item, err error) {
	err = w.store.InTransaction(func(tx storage.Transaction) error {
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
	err = w.store.InTransaction(func(tx storage.Transaction) error {
		entry, err := Find(tx, id)
		if err != nil {
			return err
		}
		item = describeEntry(tx, entry)
		return nil
	})
	return item, err
}

func describeEntry(tx storage.Transaction, entry model.Entry) Item {
	details, digest, problem := InspectCurrent(tx, entry)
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
	words := SearchWords(f.Query)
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
		return !CatalogSearch.Matches(item, words)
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
