package interaction_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type editPlan struct {
	importing.ImportPlan
	edited   []int
	metadata model.Metadata
}

func (*editPlan) Items() []importing.ImportItem {
	return []importing.ImportItem{
		{Context: "existing", Action: importing.ImportRefresh},
		{Context: "first", Action: importing.ImportAdd},
		{Context: "duplicate", Action: importing.ImportSkip},
		{Context: "second", Action: importing.ImportAdd},
		{Context: "third", Action: importing.ImportAdd},
	}
}

func (p *editPlan) EditNew(index int, metadata model.Metadata) error {
	p.edited = append(p.edited, index)
	p.metadata = metadata
	return nil
}

func TestEditImportCarriesSuggestionsUntilCancellation(t *testing.T) {
	plan := &editPlan{}
	var prompted []string
	existing := []model.Metadata{{Group: "ops", Tags: []string{"shared"}}}
	err := interaction.EditImport(plan, existing, func(name string, m *model.Metadata, values interaction.Suggestions, progress interaction.ImportProgress) error {
		if progress.Total != 3 || progress.Current != len(prompted)+1 {
			t.Errorf("进度包含非新增项：%+v", progress)
		}
		prompted = append(prompted, name)
		if name == "first" {
			m.Group = "dev"
			m.Tags = interaction.ParseTags("shared, , new, new")
			return nil
		}
		if !slices.Equal(values.Groups, []string{"ops", "dev"}) || !slices.Equal(values.Tags, []string{"shared", "new"}) {
			t.Errorf("建议应保留已有值并追加本次编辑的新值：%+v", values)
		}
		return interaction.ErrCancelled
	})
	if !errors.Is(err, interaction.ErrCancelled) || !slices.Equal(prompted, []string{"first", "second"}) ||
		!slices.Equal(plan.edited, []int{1}) {
		t.Fatalf("取消后不应更新计划或继续提问：%v %v %v", prompted, plan.edited, err)
	}
	if plan.metadata.Group != "dev" || !slices.Equal(plan.metadata.Tags, []string{"shared", "new"}) {
		t.Fatalf("计划应收到编辑后的分组和去重后的非空标签：%+v", plan.metadata)
	}
}
