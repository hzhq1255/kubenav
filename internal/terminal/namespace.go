package terminal

import (
	"errors"
	"io"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func (a app) chooseNamespace(env string) (string, activation.NamespaceTarget, error) {
	if a.fullScreenSelector() {
		name, target, err := selector.ChooseNamespace(nil, a.lang, a.namespaces, env)
		if !errors.Is(err, selector.ErrUnavailable) {
			return name, target, err
		}
	}
	// 重定向了输入但没有提供选择时，不查询集群，也不显示无法操作的菜单。
	if _, err := a.console.In.Peek(1); errors.Is(err, io.EOF) {
		return "", activation.NamespaceTarget{}, errors.New("specify a namespace with 'kubenav ns NAMESPACE' when not in an interactive terminal")
	} else if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	candidates, err := a.namespaces.Candidates(env, interaction.DefaultProbeTimeout)
	if err != nil {
		return "", activation.NamespaceTarget{}, err
	}
	name, err := selector.ChooseNumberedNamespace(a.console, candidates)
	return name, candidates.Target, err
}
