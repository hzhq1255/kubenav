package interaction_test

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func TestRemovalReferences(t *testing.T) {
	preview := activation.RemovalPreview{Copies: 2, References: []activation.Reference{
		{Path: "/first"}, {Path: "/second", Err: errors.New("private-detail")},
	}}
	got := interaction.RemovalReferences(locale.English, preview)
	if len(got.Summary) != 2 || got.Summary[0].Role != presentation.Plain ||
		got.Summary[1].Role != presentation.Warning || got.OtherShells.Role != presentation.Warning {
		t.Fatal("默认状态、副本和其他终端的提示级别不正确")
	}
	if len(got.Paths) != 2 ||
		got.Paths[0] != (interaction.DetailField{Label: "Referenced by this session's KUBECONFIG", Value: "/first", Role: presentation.Warning}) ||
		got.Paths[1] != (interaction.DetailField{Label: "Could not check KUBECONFIG path", Value: "/second", Role: presentation.Warning}) {
		t.Fatal("引用应按原顺序展示路径，检查失败只能使用固定标签")
	}
}
