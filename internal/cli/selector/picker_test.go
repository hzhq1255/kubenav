package selector

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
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
	p.Console.In = bufio.NewReader(strings.NewReader("1\n"))
	id := ""
	p.DefaultID = func() string { old := id; id = row.ID; return old }
	if _, err := p.GlobalTarget("", "Choose"); err == nil || !strings.Contains(err.Error(), "Global default changed") {
		t.Fatalf("默认变化未拦截: %v", err)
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

func TestPickerCatalogFailureStopsSelection(t *testing.T) {
	failure := errors.New("catalog unavailable")
	var menu bytes.Buffer
	input := strings.NewReader("1\n")
	p := Picker{
		Console: console.Console{In: bufio.NewReader(input), Out: &menu},
		Catalog: func() ([]environment.Item, error) { return nil, failure },
	}
	if item, err := p.Entry(""); err != failure || item.ID != "" {
		t.Fatalf("条目选择未保留目录错误：%+v %v", item, err)
	}
	if target, err := p.Target("", "Choose a context"); err != failure || target != (activation.SwitchTarget{}) {
		t.Fatalf("切换目标未保留目录错误：%+v %v", target, err)
	}
	if menu.Len() != 0 || input.Len() != 2 {
		t.Fatal("目录失败后仍显示菜单或读取输入")
	}
}

type failedPickerInput struct{ err error }

func (r failedPickerInput) Read([]byte) (int, error) { return 0, r.err }

type failedNamespaceLookup struct {
	NamespaceSource
	calls int
	err   error
}

func (s *failedNamespaceLookup) Candidates(env string, timeout time.Duration) (activation.NamespaceCandidates, error) {
	s.calls++
	if env != "dev" || timeout != interaction.DefaultProbeTimeout {
		return activation.NamespaceCandidates{}, errors.New("unexpected namespace query")
	}
	return activation.NamespaceCandidates{}, s.err
}

func TestPickerNamespaceFailureStopsSelection(t *testing.T) {
	var menu bytes.Buffer
	inputErr := errors.New("input failed")
	source := &failedNamespaceLookup{err: errors.New("lookup failed")}
	p := Picker{
		Console:    console.Console{In: bufio.NewReader(failedPickerInput{inputErr}), Out: &menu},
		Namespaces: source,
	}
	name, target, err := p.Namespace("dev")
	if err != inputErr || name != "" || target != (activation.NamespaceTarget{}) || source.calls != 0 || menu.Len() != 0 {
		t.Fatalf("输入失败后应停止查询：%q %+v %v，查询 %d 次", name, target, err, source.calls)
	}
	p.Console.In.Reset(strings.NewReader("1\n"))
	name, target, err = p.Namespace("dev")
	if err != source.err || name != "" || target != (activation.NamespaceTarget{}) || source.calls != 1 || menu.Len() != 0 {
		t.Fatalf("查询失败后应停止选择：%q %+v %v，查询 %d 次", name, target, err, source.calls)
	}
	if line, err := p.Console.In.ReadString('\n'); err != nil || line != "1\n" {
		t.Fatalf("查询失败后选择行被消费：%q %v", line, err)
	}
}
