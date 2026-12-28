package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/probe"
)

type failedProbeDirectory struct{ environment.Directory }

func (failedProbeDirectory) Entries() ([]model.Entry, error) {
	return nil, errors.New("private-entries")
}

func (failedProbeDirectory) Item(string) (environment.Item, error) {
	return environment.Item{}, errors.New("private-item")
}

type lateCancelProbe struct {
	probe.Observation
	cancel func()
	err    error
}

func (p lateCancelProbe) ProbeEntry(context.Context, string, time.Duration) (kube.Result, error) {
	// 用例返回前模拟用户按键，结果已经由发布阶段确定。
	p.cancel()
	return kube.Result{Status: kube.Available}, p.err
}

func namedConfig(context, server, namespace string) string {
	ns := ""
	if namespace != "" {
		ns = ", namespace: " + namespace
	}
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %s
clusters: [{name: c, cluster: {server: %q}}]
users: [{name: u, user: {token: t}}]
contexts: [{name: %s, context: {cluster: c, user: u%s}}]
`, context, server, context, ns)
}

func importListFixtures(t *testing.T) (sandbox, string, string) {
	t.Helper()
	env := isolate(t)
	alpha := filepath.Join(env.home, "alpha.yaml")
	beta := filepath.Join(env.home, "beta.yaml")
	put(t, alpha, namedConfig("alpha-ctx", "https://alpha.example.invalid", "alpha-ns"))
	put(t, beta, namedConfig("beta-ctx", "https://beta.example.invalid", ""))
	invoke(t, "y\n", "import", "--no-edit", "--name", "Alpha", "--group", "platform", "--tags", "prod,core", alpha)
	invoke(t, "y\n", "import", "--no-edit", "--name", "Beta", "--group", "platform", "--tags", "dev", beta)
	return env, alpha, beta
}
