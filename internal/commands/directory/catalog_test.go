package directory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/library"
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

func catalogFixture(t *testing.T, probe catalog.Probe) (library.Store, catalog.Entry) {
	t.Helper()
	store, err := library.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := catalog.Entry{
		ID: strings.Repeat("d", 32), Name: "alpha", Context: "ctx-a",
		Digest: library.Digest([]byte(catalogConfig)), Probe: probe,
	}
	if err := store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: entry, Data: []byte(catalogConfig)}})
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
		probe   catalog.Probe
		problem error
		want    catalog.ProbeOutcome
	}{
		{"passed before expiry", catalog.Probe{Time: cutoff.Add(time.Nanosecond), Outcome: catalog.ProbePassed}, nil, catalog.ProbePassed},
		{"failed before expiry", catalog.Probe{Time: cutoff.Add(time.Nanosecond), Outcome: catalog.ProbeFailed}, nil, catalog.ProbeFailed},
		{"passed at expiry", catalog.Probe{Time: cutoff, Outcome: catalog.ProbePassed}, nil, catalog.ProbeUnknown},
		{"failed at expiry", catalog.Probe{Time: cutoff, Outcome: catalog.ProbeFailed}, nil, catalog.ProbeUnknown},
		{"passed after expiry", catalog.Probe{Time: cutoff.Add(-time.Nanosecond), Outcome: catalog.ProbePassed}, nil, catalog.ProbeUnknown},
		{"failed after expiry", catalog.Probe{Time: cutoff.Add(-time.Nanosecond), Outcome: catalog.ProbeFailed}, nil, catalog.ProbeUnknown},
		{"future", catalog.Probe{Time: now.Add(time.Nanosecond), Outcome: catalog.ProbePassed}, nil, catalog.ProbeUnknown},
		{"missing time", catalog.Probe{Outcome: catalog.ProbeFailed}, nil, catalog.ProbeUnknown},
		{"missing outcome", catalog.Probe{Time: now, Status: kube.Available}, nil, catalog.ProbeUnknown},
		{"empty history", catalog.Probe{}, nil, catalog.ProbeUnknown},
		{"broken despite success", catalog.Probe{Time: now, Outcome: catalog.ProbePassed}, os.ErrInvalid, catalog.ProbeFailed},
		{"broken without history", catalog.Probe{}, os.ErrInvalid, catalog.ProbeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := Item{Entry: catalog.Entry{Probe: tc.probe}, ConfigProblem: tc.problem}
			if got := item.Availability(now); got != tc.want {
				t.Fatalf("Availability() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStatusFilterUsesServiceDespiteAuthenticationFailure(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	item := Item{Entry: catalog.Entry{Probe: catalog.Probe{
		Time: now, Status: kube.Available, Outcome: catalog.ProbeFailed,
	}}}
	if got := item.Availability(now); got != catalog.ProbeFailed {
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
		old    catalog.ProbeOutcome
		edited string
		want   catalog.ProbeOutcome
		status string
	}{
		{"server changed after success", catalog.ProbePassed, strings.Replace(catalogConfig, "a.example.invalid", "b.example.invalid", 1), catalog.ProbeUnknown, kube.Available},
		{"token changed after failure", catalog.ProbeFailed, strings.Replace(catalogConfig, "token: t", "token: replacement", 1), catalog.ProbeUnknown, kube.Available},
		{"broken config takes priority", catalog.ProbePassed, "invalid: [", catalog.ProbeFailed, kube.Invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := catalog.Probe{Time: now.Add(-time.Hour), Status: kube.Available, Version: "v1.30.0", Outcome: tc.old}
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
			if item.ViewedDigest != library.Digest([]byte(tc.edited)) || item.Digest != entry.Digest || item.ViewedDigest == item.Digest {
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
	store, entry := catalogFixture(t, catalog.Probe{})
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
	if err := store.With(func(tx *library.Session) error {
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
