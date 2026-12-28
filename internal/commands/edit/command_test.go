package edit

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type readOnlyDirectory struct{}

func (readOnlyDirectory) Entries() ([]model.Entry, error) { return nil, nil }
func (readOnlyDirectory) Edit(model.Entry, model.Metadata) error {
	panic("预览失败后不应写入")
}

func TestEditStopsAtPreviewFailure(t *testing.T) {
	failure := errors.New("preview failed")
	cmd := New(Options{
		Directory: readOnlyDirectory{},
		Choose: func(query, title string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected", Name: "old"}}, nil
		},
		Form: func(_ string, metadata *model.Metadata, _ interaction.Suggestions) error {
			metadata.Name = "new"
			return nil
		},
		Preview: func(original model.Entry, edited model.Metadata, changed bool) error {
			if !changed || original.ID != "selected" || original.Name != "old" || edited.Name != "new" {
				t.Fatal("预览缺少选中条目的原始信息或编辑结果")
			}
			return failure
		},
		Confirm: func(string) error { t.Fatal("预览失败后不应确认"); return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"old"})
	if err := cmd.Execute(); err != failure {
		t.Fatalf("预览错误变为 %v", err)
	}
}
