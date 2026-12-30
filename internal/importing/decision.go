package importing

import (
	"errors"
	"slices"
	"strings"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// importKey 只去掉不影响逐段解析的拼写差异。绝对路径在根目录向上仍是根目录。
func importKey(s model.Source) model.Source {
	switch s.Kind {
	case "file":
		s.Locator = sourcePath(s.Locator)
	case "ssh":
		s.Path = sourcePath(s.Path)
	}
	return s
}

func sourcePath(name string) string {
	absolute := strings.HasPrefix(name, "/")
	var parts []string
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || (absolute && len(parts) == 0 && part == "..") {
			continue
		}
		parts = append(parts, part)
	}
	result := strings.Join(parts, "/")
	if absolute {
		return "/" + result
	}
	return result
}

type ImportAction uint8

const (
	ImportAdd ImportAction = iota
	ImportSkip
	ImportRefresh
	ImportUnchanged
)

// PlansWrite 只表示计划写入，实际写入的条目以 Commit 成功返回的 ID 为准。
func (a ImportAction) PlansWrite() bool {
	return a == ImportAdd || a == ImportRefresh
}

type ImportReason uint8

const (
	ImportNew ImportReason = iota
	ImportIdentical
	ImportSameBatch
	ImportSameServerInBatch
	ImportKeepMetadata
	ImportRequiresRefresh
)

// importCandidate 只包含判断新增、跳过或刷新所需的目录信息，不包含凭据。
type importCandidate struct {
	Source                  model.Source
	ExactSource             model.Source
	Context, Digest, Server string
}

type importDecision struct {
	Action             ImportAction
	Reason             ImportReason
	ID, PreviousDigest string
}

// planImport 按 ID 顺序处理多条旧记录，保持选择规则独立于查询顺序。
func planImport(items []importCandidate, entries []model.Entry, refresh bool) ([]importDecision, error) {
	entries = slices.Clone(entries)
	for i := range entries {
		entries[i].Source = importKey(entries[i].Source)
	}
	slices.SortFunc(entries, func(a, b model.Entry) int { return strings.Compare(a.ID, b.ID) })
	result := make([]importDecision, len(items))
	for i, item := range items {
		decision, err := planEntry(item, entries, refresh)
		if err != nil {
			return nil, err
		}
		result[i] = decision
		if result[i].Action != ImportAdd {
			continue
		}
		for j, previous := range items[:i] {
			if previous.Digest == item.Digest && result[j].Action.PlansWrite() {
				result[i] = importDecision{Action: ImportSkip, Reason: ImportSameBatch}
				break
			}
			if previous.Server == item.Server {
				result[i].Reason = ImportSameServerInBatch
			}
		}
	}
	return result, nil
}

func planEntry(item importCandidate, entries []model.Entry, refresh bool) (importDecision, error) {
	item.Source = importKey(item.Source)
	item.ExactSource = importKey(item.ExactSource)
	// 软链轮换后原路径可能与旧规范路径指向同一目录，优先刷新已记录原路径的条目。
	if item.ExactSource.Kind != "" && item.ExactSource != item.Source && slices.ContainsFunc(entries, func(e model.Entry) bool {
		return e.Source == item.ExactSource && e.Context == item.Context
	}) {
		item.Source = item.ExactSource
	}
	decision := importDecision{Action: ImportAdd, Reason: ImportNew}
	var matched *model.Entry
	for i := range entries {
		entry := &entries[i]
		if entry.Source == item.Source && entry.Context == item.Context {
			if matched != nil {
				return importDecision{}, errors.New("multiple entries match the import source and context")
			}
			matched = entry
		}
		if entry.Digest == item.Digest {
			decision = importDecision{Action: ImportSkip, Reason: ImportIdentical, ID: entry.ID, PreviousDigest: entry.Digest}
		}
	}
	if matched == nil {
		return decision, nil
	}
	decision = importDecision{ID: matched.ID, PreviousDigest: matched.Digest}
	switch {
	case refresh:
		decision.Action, decision.Reason = ImportRefresh, ImportKeepMetadata
	case matched.Digest == item.Digest:
		decision.Action, decision.Reason = ImportSkip, ImportIdentical
	default:
		decision.Action, decision.Reason = ImportUnchanged, ImportRequiresRefresh
	}
	return decision, nil
}
