package terminal

import (
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/commands/directory"
	"github.com/hzhq1255/kubenav/internal/commands/importconfig"
	"github.com/hzhq1255/kubenav/internal/commands/probe"
	"github.com/hzhq1255/kubenav/internal/commands/transfer"
	"github.com/hzhq1255/kubenav/internal/library"
	"os"
)

func newApp(home string, store library.Store) app {
	marker, ok := os.LookupEnv("KUBENAV_SESSION")
	if ok && marker == "" {
		marker = "invalid"
	}
	environment := activation.NewRuntime(home, store, marker, os.Getenv("KUBECONFIG"))
	return app{
		runtime:     environment,
		lookup:      store,
		local:       ok,
		environment: environment,
		namespaces:  environment,
		directory:   directory.New(store),
		importer:    importconfig.New(home, store, environment),
		repairer:    importconfig.NewRepairer(home, store),
		observation: probe.New(store, environment),
		transfer:    transfer.New(home, store),
	}
}
