package terminal

import (
	"errors"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func (a app) switchNotice(id string, relative kube.RelativeReferences) string {
	return interaction.SwitchNotice(a.lang, a.local, a.directory, a.environment, id, relative)
}

func (a app) choose(query string) (environment.Item, error) {
	return a.chooseWithTitle(query, "Choose a context")
}

func (a app) chooseWithTitle(query, title string) (environment.Item, error) {
	rows, err := a.directory.Catalog()
	if err != nil {
		return environment.Item{}, err
	}
	return a.chooseFrom(rows, query, title)
}

func (a app) chooseFrom(rows []environment.Item, query, title string) (environment.Item, error) {
	item, _, err := a.selectEntry(rows, query, title)
	return item, err
}

func (a app) chooseTarget(query, title string) (activation.SwitchTarget, error) {
	rows, err := a.directory.Catalog()
	if err != nil {
		return activation.SwitchTarget{}, err
	}
	item, viewed, err := a.selectEntry(rows, query, title)
	if err != nil {
		return activation.SwitchTarget{}, err
	}
	if viewed {
		return activation.ViewedTarget(item.ID, item.Name, item.ViewedDigest), nil
	}
	return activation.SwitchTarget{ID: item.ID}, nil
}

// 只有确实展示过候选的交互才需要在写入时复核所见版本。
func (a app) selectEntry(rows []environment.Item, query, title string) (item environment.Item, viewed bool, err error) {
	if len(rows) == 0 {
		return environment.Item{}, false, errors.New("The library is empty. Add an entry with kubenav import.")
	}
	rows = environment.Candidates(rows, query)
	if query != "" && len(rows) == 1 {
		return rows[0], false, nil
	}
	if len(rows) == 0 {
		return environment.Item{}, false, errors.New("no matching entries")
	}
	item, err = a.chooseMenu(rows, query, title)
	return item, true, err
}

func (a app) chooseMenu(rows []environment.Item, query, title string) (environment.Item, error) {
	if a.fullScreenSelector() {
		item, err := selector.Choose(nil, a.lang, a.environment.DefaultID, rows, title)
		if !errors.Is(err, selector.ErrUnavailable) {
			return item, err
		}
	}
	return selector.ChooseNumbered(a.console, a.terminal, a.environment.DefaultID, rows, query, title)
}
