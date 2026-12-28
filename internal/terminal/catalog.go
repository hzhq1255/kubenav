package terminal

import (
	"github.com/hzhq1255/kubenav/internal/cli/selector"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func (a app) switchNotice(id string, relative kube.RelativeReferences) string {
	return interaction.SwitchNotice(a.lang, a.local, a.directory, a.environment, id, relative)
}

func (a app) picker() selector.Picker {
	// 批量探测可以直接使用已有候选，只有实际选择时才需要目录和默认入口。
	directory, current := a.directory, a.environment
	return selector.Picker{
		Console: a.console, Terminal: a.terminal, Namespaces: a.namespaces,
		Catalog:   func() ([]environment.Item, error) { return directory.Catalog() },
		DefaultID: func() string { return current.DefaultID() },
	}
}
