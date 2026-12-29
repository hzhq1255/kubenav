package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const catalogConfig = `apiVersion: v1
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

func catalogFixture(t *testing.T, probe model.Probe) (storage.Store, model.Entry) {
	t.Helper()
	store, err := storage.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := model.Entry{
		ID: strings.Repeat("d", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest([]byte(catalogConfig)), Probe: probe,
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: []byte(catalogConfig)}})
	}); err != nil {
		t.Fatal(err)
	}
	return store, entry
}

func TestItemAvailability(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-24 * time.Hour)
	for _, tc := range []struct {
		name    string
		probe   model.Probe
		problem error
		want    model.ProbeOutcome
	}{
		{"passed before expiry", model.Probe{Time: cutoff.Add(time.Nanosecond), Outcome: model.ProbePassed}, nil, model.ProbePassed},
		{"failed before expiry", model.Probe{Time: cutoff.Add(time.Nanosecond), Outcome: model.ProbeFailed}, nil, model.ProbeFailed},
		{"passed at expiry", model.Probe{Time: cutoff, Outcome: model.ProbePassed}, nil, model.ProbeUnknown},
		{"failed at expiry", model.Probe{Time: cutoff, Outcome: model.ProbeFailed}, nil, model.ProbeUnknown},
		{"passed after expiry", model.Probe{Time: cutoff.Add(-time.Nanosecond), Outcome: model.ProbePassed}, nil, model.ProbeUnknown},
		{"failed after expiry", model.Probe{Time: cutoff.Add(-time.Nanosecond), Outcome: model.ProbeFailed}, nil, model.ProbeUnknown},
		{"future", model.Probe{Time: now.Add(time.Nanosecond), Outcome: model.ProbePassed}, nil, model.ProbeUnknown},
		{"missing time", model.Probe{Outcome: model.ProbeFailed}, nil, model.ProbeUnknown},
		{"missing outcome", model.Probe{Time: now, Status: kube.Available}, nil, model.ProbeUnknown},
		{"empty history", model.Probe{}, nil, model.ProbeUnknown},
		{"broken despite success", model.Probe{Time: now, Outcome: model.ProbePassed}, os.ErrInvalid, model.ProbeFailed},
		{"broken without history", model.Probe{}, os.ErrInvalid, model.ProbeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := Item{Entry: model.Entry{Probe: tc.probe}, ConfigProblem: tc.problem}
			if got := item.Availability(now); got != tc.want {
				t.Fatalf("Availability() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStatusFilterUsesServiceDespiteAuthenticationFailure(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	item := Item{Entry: model.Entry{Probe: model.Probe{
		Time: now, Status: kube.Available, Outcome: model.ProbeFailed,
	}}}
	if got := item.Availability(now); got != model.ProbeFailed {
		t.Fatalf("Availability() = %v, want ProbeFailed", got)
	}
	if got := (Filter{Status: kube.Available}).Apply([]Item{item}); len(got) != 1 {
		t.Fatal("服务可用但认证失败的条目应匹配 available")
	}
}

func TestCatalogAvailabilityAfterExternalEdit(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		old    model.ProbeOutcome
		edited string
		want   model.ProbeOutcome
		status string
	}{
		{"server changed after success", model.ProbePassed, strings.Replace(catalogConfig, "a.example.invalid", "b.example.invalid", 1), model.ProbeUnknown, kube.Available},
		{"token changed after failure", model.ProbeFailed, strings.Replace(catalogConfig, "token: t", "token: replacement", 1), model.ProbeUnknown, kube.Available},
		{"broken config takes priority", model.ProbePassed, "invalid: [", model.ProbeFailed, kube.Invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := model.Probe{Time: now.Add(-time.Hour), Status: kube.Available, Version: "v1.30.0", Outcome: tc.old}
			store, entry := catalogFixture(t, probe)
			path := store.Path(entry.ID)
			if err := os.WriteFile(path, []byte(tc.edited), 0600); err != nil {
				t.Fatal(err)
			}
			dir := New(store)
			items, err := dir.Catalog()
			if err != nil || len(items) != 1 {
				t.Fatalf("Catalog() returned %d items, err = %v", len(items), err)
			}
			item := items[0]
			if item.ViewedDigest != storage.Digest([]byte(tc.edited)) || item.Digest != entry.Digest || item.ViewedDigest == item.Digest {
				t.Fatal("列表应分别保留当前文件摘要与原目录摘要")
			}
			if got := item.Availability(now); got != tc.want {
				t.Errorf("Availability() = %v, want %v", got, tc.want)
			}
			if item.Status() != tc.status || item.Probe != probe {
				t.Errorf("Status() = %q, want %q; probe unchanged = %t", item.Status(), tc.status, item.Probe == probe)
			}
			saved, err := dir.Entries()
			if err != nil || len(saved) != 1 || saved[0].Digest != entry.Digest || saved[0].Probe != probe {
				t.Fatalf("列表不应接管外改或改写探测历史: %v", err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != tc.edited {
				t.Fatalf("列表不应改写受管文件: %v", err)
			}
		})
	}
}

func TestCatalogShowsCurrentConfigWithoutAdopting(t *testing.T) {
	store, entry := catalogFixture(t, model.Probe{})
	edited := strings.Replace(catalogConfig, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}

	items, err := New(store).Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ConfigProblem != nil || items[0].Namespace != "team-a" {
		t.Fatalf("catalog = %+v; want current namespace without problem", items)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if entries[0].Digest != entry.Digest {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("普通列表不应改写摘要: %v", err)
	}
}
