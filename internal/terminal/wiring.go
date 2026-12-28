package terminal

import (
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/transfer"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/storage"
	"os"
)

func newApp(home string, store storage.Store) app {
	marker, ok := os.LookupEnv("KUBENAV_SESSION")
	if ok && marker == "" {
		marker = "invalid"
	}
	runtime := activation.NewRuntime(home, store, marker, os.Getenv("KUBECONFIG"))
	return app{
		runtime:     runtime,
		lookup:      store,
		local:       ok,
		environment: runtime,
		namespaces:  runtime,
		directory:   environment.New(store),
		importer:    importconfig.New(home, store, runtime),
		repairer:    importconfig.NewRepairer(home, store),
		observation: probe.New(store, runtime),
		transfer:    transfer.New(home, store),
	}
}
