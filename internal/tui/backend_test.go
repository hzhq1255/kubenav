package tui

import (
	"os"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/storage"
)

type app struct {
	environment activation.Environment
	directory   environment.Directory
	importer    importing.Importer
	repairer    importing.Repairer
	observation probe.EntryProber
	transfer    backup.Transfer
	runtime     activation.Runtime
	local       bool
	lang        locale.Language
}

func newApp(home string, store storage.Store) app {
	marker, ok := os.LookupEnv("KUBENAV_SESSION")
	if ok && marker == "" {
		marker = "invalid"
	}
	runtime := activation.NewRuntime(home, store, marker, os.Getenv("KUBECONFIG"))
	return app{
		environment: runtime, runtime: runtime, local: ok,
		directory: environment.New(store), importer: importing.New(home, store, runtime),
		repairer: importing.NewRepairer(home, store), observation: probe.New(store, runtime),
		transfer: backup.NewTransfer(home, store),
	}
}

func testApp(env sandbox, lang locale.Language) app {
	a := newApp(env.home, env.store)
	a.lang = lang
	return a
}

func (a app) exact(query string) (string, error) {
	entries, err := a.directory.Entries()
	if err != nil {
		return "", err
	}
	return environment.ExactID(entries, query)
}

func (a app) tuiBackend() Backend {
	return Backend{
		Environment: a.environment, Directory: a.directory, Importer: a.importer,
		Repairer: a.repairer, Observation: a.observation, Transfer: a.transfer,
		Runtime: a.runtime, Lang: a.lang, Local: a.local,
		CanAuthenticateSSH: func() bool { return false },
	}
}
