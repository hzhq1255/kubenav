package selector

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestPickerTargetRequiresDisplayedSnapshot(t *testing.T) {
	row := environment.Item{Entry: model.Entry{ID: "alpha-id", Name: "Alpha"}, ViewedDigest: "seen"}
	var menu bytes.Buffer
	p := Picker{
		Console:   console.Console{In: bufio.NewReader(strings.NewReader("1\n")), Out: &menu},
		Catalog:   func() ([]environment.Item, error) { return []environment.Item{row}, nil },
		DefaultID: func() string { return row.ID },
	}
	got, err := p.Target("Alpha", "Choose a context")
	if err != nil || got != (activation.SwitchTarget{ID: row.ID}) || menu.Len() != 0 {
		t.Fatalf("唯一命中不应绑定未展示的快照：%+v %v %q", got, err, menu.String())
	}
	got, err = p.Target("", "Choose a context")
	if err != nil || got != activation.ViewedTarget(row.ID, row.Name, row.ViewedDigest) || !strings.Contains(menu.String(), row.Name) {
		t.Fatalf("菜单选择应保留展示的快照：%+v %v %q", got, err, menu.String())
	}
}

func TestPickerNamespaceEOFBeforeLookup(t *testing.T) {
	var menu bytes.Buffer
	// 空输入时不应调用任何候选来源。
	p := Picker{Console: console.Console{In: bufio.NewReader(strings.NewReader("")), Out: &menu}}
	_, _, err := p.Namespace("dev")
	if err == nil || err.Error() != "specify a namespace with 'kubenav ns NAMESPACE' when not in an interactive terminal" || menu.Len() != 0 {
		t.Fatalf("空输入不应显示菜单：%v %q", err, menu.String())
	}
}
