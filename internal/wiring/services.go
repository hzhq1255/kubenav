package wiring

import (
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type Services struct {
	Runtime     activation.Runtime
	Local       bool
	Directory   environment.Directory
	Importer    importing.Importer
	Repairer    importing.Repairer
	Observation probe.Observation
	Transfer    backup.Transfer
	Lookup      interface {
		LookupEntries() ([]model.Entry, error)
	}
}

func New(home, root string) (Services, error) {
	store, err := storage.New(root)
	if err != nil {
		return Services{}, err
	}
	store.MigrationBackup = backup.MigrationBackup
	return Bind(home, store), nil
}

// Bind 保留调用方已有库的迁移策略，所有用例共享同一运行时和库。
func Bind(home string, store storage.Store) Services {
	marker, ok := os.LookupEnv("KUBENAV_SESSION")
	if ok && marker == "" {
		marker = "invalid"
	}
	runtime := activation.NewRuntime(home, store, marker, os.Getenv("KUBECONFIG"))
	return Services{
		Runtime:     runtime,
		Lookup:      store,
		Local:       ok,
		Directory:   environment.New(store),
		Importer:    importing.New(home, store, runtime),
		Repairer:    importing.NewRepairer(home, store),
		Observation: probe.New(store, runtime),
		Transfer:    backup.NewTransfer(home, store),
	}
}
