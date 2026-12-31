package selector

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/cli/view"
	"github.com/hzhq1255/kubenav/internal/common/errs"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type Picker struct {
	Console    console.Console
	Terminal   bool
	Switching  bool
	Catalog    func() ([]environment.Item, error)
	DefaultID  func() string
	Namespaces interface {
		NamespaceSource
		Candidates(string, time.Duration) (activation.NamespaceCandidates, error)
	}
}

func (p Picker) fullScreen() bool {
	return p.Terminal && view.IsTerminal(p.Console.Out) && os.Getenv("TERM") != "dumb"
}

func (p Picker) Entry(query string) (environment.Item, error) {
	return p.WithTitle(query, "Choose a context")
}

func (p Picker) WithTitle(query, title string) (environment.Item, error) {
	rows, err := p.Catalog()
	if err != nil {
		return environment.Item{}, err
	}
	return p.From(rows, query, title)
}

func (p Picker) From(rows []environment.Item, query, title string) (environment.Item, error) {
	item, _, err := p.selectEntry(rows, query, title)
	return item, err
}

// GlobalTarget 只比较菜单实际展示过的默认标记；唯一命中直接执行。
func (p Picker) GlobalTarget(query, title string) (activation.SwitchTarget, error) {
	read := p.DefaultID
	var shown string
	var viewed bool
	p.DefaultID = func() string { shown, viewed = read(), true; return shown }
	target, err := p.Target(query, title)
	if err == nil && viewed && read() != shown {
		return activation.SwitchTarget{}, errs.New("Global default changed; select the target again.")
	}
	return target, err
}

func (p Picker) Target(query, title string) (activation.SwitchTarget, error) {
	rows, err := p.Catalog()
	if err != nil {
		return activation.SwitchTarget{}, err
	}
	item, viewed, err := p.selectEntry(rows, query, title)
	if err != nil {
		return activation.SwitchTarget{}, err
	}
	if viewed {
		return activation.ViewedTarget(item.ID, item.Name, item.ViewedDigest), nil
	}
	return activation.SwitchTarget{ID: item.ID}, nil
}

// 只有确实展示过候选的交互才需要在写入时复核所见版本。
func (p Picker) selectEntry(rows []environment.Item, query, title string) (item environment.Item, viewed bool, err error) {
	if len(rows) == 0 {
		return environment.Item{}, false, errs.New("The library is empty. Add an entry with kubenav import.")
	}
	rows = environment.Candidates(rows, query)
	if query != "" && len(rows) == 1 {
		return rows[0], false, nil
	}
	if len(rows) == 0 {
		return environment.Item{}, false, errs.New("no matching entries")
	}
	item, err = p.chooseMenu(rows, query, title)
	return item, true, err
}

func (p Picker) chooseMenu(rows []environment.Item, query, title string) (environment.Item, error) {
	if p.fullScreen() {
		item, err := choose(nil, p.Console.Lang, p.DefaultID, rows, title, p.Switching)
		if !errors.Is(err, ErrUnavailable) {
			return item, err
		}
	}
	return chooseNumbered(p.Console, p.Terminal, p.DefaultID, rows, query, title)
}

func (p Picker) Namespace(env string) (string, activation.NamespaceTarget, error) {
	if p.fullScreen() {
		name, target, err := chooseNamespace(nil, p.Console.Lang, p.Namespaces, env)
		if !errors.Is(err, ErrUnavailable) {
			return name, target, err
		}
	}
	// 重定向了输入但没有提供选择时，不查询集群，也不显示无法操作的菜单。
	if _, err := p.Console.In.Peek(1); errors.Is(err, io.EOF) {
		return "", activation.NamespaceTarget{}, errs.New("specify a namespace with 'kubenav ns NAMESPACE' when not in an interactive terminal")
	} else if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	candidates, err := p.Namespaces.Candidates(env, interaction.DefaultProbeTimeout)
	if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	name, err := chooseNumberedNamespace(p.Console, candidates)
	return name, candidates.Target, err
}
