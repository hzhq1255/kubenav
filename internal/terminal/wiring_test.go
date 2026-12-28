package terminal

import (
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/internal/wiring"
)

func newApp(home string, store storage.Store) app {
	return bindApp(wiring.Bind(home, store))
}
