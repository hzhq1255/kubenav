package environment

import (
	"errors"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

// ExactID 先匹配完整稳定 ID，再匹配唯一的原始名称。
func ExactID(entries []model.Entry, query string) (string, error) {
	var id string
	count := 0
	for _, e := range entries {
		if e.ID == query {
			return e.ID, nil
		}
		if e.Name == query {
			id = e.ID
			count++
		}
	}
	if count > 1 {
		return "", errors.New("ambiguous name; specify an entry ID")
	}
	if count == 0 {
		return "", errors.New("no matching entries")
	}
	return id, nil
}
