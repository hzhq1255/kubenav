package probe

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/tools/clientcmd/api"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
)

type staticProber struct{ result kube.Result }

func (p staticProber) Probe(context.Context, *api.Config, time.Duration) kube.Result { return p.result }

func TestProbeAdoptsExternalEdit(t *testing.T) {
	store, err := library.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	contents := `apiVersion: v1
kind: Config
current-context: ctx-a
clusters:
- name: c
  cluster: {server: https://a.example.invalid}
users:
- name: u
  user: {token: t}
contexts:
- name: ctx-a
  context: {cluster: c, user: u, namespace: default}
`
	entry := catalog.Entry{
		ID: strings.Repeat("b", 32), Name: "alpha", Context: "ctx-a",
		Digest: library.Digest([]byte(contents)),
	}
	if err := store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: entry, Data: []byte(contents)}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(contents, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}

	observation := observation{store: store, prober: staticProber{result: kube.Result{Status: kube.Available}}}
	result, err := observation.ProbeEntry(context.Background(), entry.ID, time.Second)
	if err != nil || result.Status != kube.Available {
		t.Fatalf("probe = %+v, %v; want available", result, err)
	}
	if err := store.With(func(tx *library.Session) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if entries[0].Digest != library.Digest([]byte(edited)) || entries[0].Probe.Status != kube.Available {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("probe 接管/保存失败: %v", err)
	}
}
