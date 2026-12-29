package probe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"k8s.io/client-go/tools/clientcmd/api"
)

type staticProber struct {
	result kube.Result
	during func()
}

func (p staticProber) Probe(context.Context, *api.Config, time.Duration) kube.Result {
	if p.during != nil {
		p.during()
	}
	return p.result
}

func TestFailureReason(t *testing.T) {
	for _, tc := range []struct {
		status, identity, want string
	}{
		{kube.Network, kube.Authentication, kube.Network},
		{kube.Forbidden, "", kube.Forbidden},
		{kube.Authentication, "", kube.Authentication},
		{kube.Available, kube.Authentication, kube.Authentication}, // 401 或匿名身份
		{kube.Available, kube.Verified, ""},
		{kube.Available, kube.Forbidden, ""},
		{kube.Available, kube.UnsupportedReview, ""},
		{kube.Available, kube.Timeout, ""},
		{kube.Available, kube.Unverified, ""},
		{kube.Available, "", ""},
	} {
		if got := FailureReason(kube.Result{Status: tc.status, Identity: tc.identity}); got != tc.want {
			t.Errorf("FailureReason(%q, %q) = %q; want %q", tc.status, tc.identity, got, tc.want)
		}
	}
}

const contents = `apiVersion: v1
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

func probeFixture(t *testing.T) (storage.Store, model.Entry) {
	t.Helper()
	return probeFixtureWithConfig(t, contents)
}

func probeFixtureWithConfig(t *testing.T, data string) (storage.Store, model.Entry) {
	t.Helper()
	store, err := storage.New(filepath.Join(t.TempDir(), "library"))
	if err != nil {
		t.Fatal(err)
	}
	entry := model.Entry{
		ID: strings.Repeat("b", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest([]byte(data)),
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: []byte(data)}})
	}); err != nil {
		t.Fatal(err)
	}
	return store, entry
}

func readEntry(t *testing.T, store storage.Store, id string) model.Entry {
	t.Helper()
	var entry model.Entry
	if err := store.InTransaction(func(tx storage.Transaction) error {
		var err error
		entry, err = environment.Find(tx, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestProbeCancellationAtCompletion(t *testing.T) {
	completed := kube.Result{
		Status: kube.Available, Version: "v1.30.0", Identity: kube.Verified,
		ReviewAttempts: []kube.ReviewAttempt{{Version: "v1", HTTPStatus: 201}},
	}
	for _, tc := range []struct {
		name    string
		result  kube.Result
		wantErr error
	}{
		{"entry", completed, context.Canceled},
		{"current", completed, context.Canceled},
		{"external", completed, nil},
		{"entry-interrupted", kube.Result{}, context.Canceled},
		{"current-interrupted", kube.Result{}, context.Canceled},
		{"external-interrupted", kube.Result{}, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, entry := probeFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			external := strings.HasPrefix(tc.name, "external")
			reader := activeFunc(func(_ context.Context, env string) (kube.Active, *model.Entry, error) {
				active, err := kube.NewEffectiveLoader().Current("", env)
				if external {
					return active, nil, err
				}
				return active, &entry, err
			})
			o := observation{store: store, active: reader, prober: staticProber{result: tc.result, during: cancel}}
			var got kube.Result
			var err error
			if strings.HasPrefix(tc.name, "entry") {
				got, err = o.ProbeEntry(ctx, entry.ID, time.Second)
			} else {
				var row ProbeResult
				row, err = o.ProbeCurrent(ctx, store.Path(entry.ID), time.Second)
				got = row.Result
				wantID, wantName := "", ""
				if tc.result.Status != "" {
					wantName = entry.Context
					if !external {
						wantID, wantName = entry.ID, entry.Name
					}
				}
				if row.ID != wantID || row.Name != wantName {
					t.Errorf("unexpected row id=%q name=%q", row.ID, row.Name)
				}
			}
			if !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(got, tc.result) {
				t.Errorf("result=%+v err=%v; want %+v, %v", got, err, tc.result, tc.wantErr)
			}
			if readEntry(t, store, entry.ID).Probe != entry.Probe {
				t.Error("cancellation changed history")
			}
		})
	}
}

func TestProbeAdoptsExternalEdit(t *testing.T) {
	store, entry := probeFixture(t)
	edited := strings.Replace(contents, "namespace: default", "namespace: team-a", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}

	observation := observation{store: store, prober: staticProber{result: kube.Result{Status: kube.Available}}}
	result, err := observation.ProbeEntry(context.Background(), entry.ID, time.Second)
	if err != nil || result.Status != kube.Available {
		t.Fatalf("probe = %+v, %v; want available", result, err)
	}
	saved := readEntry(t, store, entry.ID)
	if saved.Digest != storage.Digest([]byte(edited)) || saved.Probe.Status != kube.Available || saved.Probe.Outcome != model.ProbePassed {
		t.Fatalf("probe 接管/保存失败: digest=%s probe=%+v", saved.Digest, saved.Probe)
	}
}

func TestProbeSavesAuthenticationFailureWithAvailableService(t *testing.T) {
	store, entry := probeFixture(t)
	result := kube.Result{Status: kube.Available, Version: "v1.30.0", Identity: kube.Authentication}
	o := observation{store: store, prober: staticProber{result: result}}
	if _, err := o.ProbeEntry(context.Background(), entry.ID, time.Second); err != nil {
		t.Fatal(err)
	}
	got := readEntry(t, store, entry.ID).Probe
	if got.Time.IsZero() || got.Status != kube.Available || got.Version != result.Version || got.Outcome != model.ProbeFailed {
		t.Fatalf("saved probe = %+v", got)
	}
}

func TestProbeKeepsResultWhenDiskChangesDuringRequest(t *testing.T) {
	store, entry := probeFixture(t)
	edited := strings.Replace(contents, "token: t", "token: newer", 1)
	want := kube.Result{Status: kube.Available, Version: "v1.30.0", Identity: kube.Forbidden,
		ReviewAttempts: []kube.ReviewAttempt{{Version: "v1", HTTPStatus: 403}}}
	o := observation{store: store, prober: staticProber{result: want, during: func() {
		if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
			t.Fatal(err)
		}
	}}}
	got, err := o.ProbeEntry(context.Background(), entry.ID, time.Second)
	if err == nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("probe = %+v, %v; want completed result and save error", got, err)
	}
	saved := readEntry(t, store, entry.ID)
	if saved.Digest != entry.Digest || saved.Probe != entry.Probe {
		t.Fatal("stale probe changed catalog")
	}
	if data, err := os.ReadFile(store.Path(entry.ID)); err != nil || string(data) != edited {
		t.Fatalf("external edit lost: %v", err)
	}
}

type cancelOnRead struct {
	storage.Transaction
	cancel context.CancelFunc
}

func (tx cancelOnRead) Read(entry model.Entry) ([]byte, error) {
	data, err := tx.Transaction.Read(entry)
	tx.cancel()
	return data, err
}

type cancelBeforePublish struct {
	storage.Store
	cancel context.CancelFunc
}

func (s cancelBeforePublish) InTransaction(fn func(storage.Transaction) error) error {
	return s.Store.InTransaction(func(tx storage.Transaction) error {
		return fn(cancelOnRead{tx, s.cancel})
	})
}

func TestSaveProbeCanceledAfterDigestCheck(t *testing.T) {
	store, entry := probeFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	o := observation{store: cancelBeforePublish{store, cancel}}
	err := o.saveProbe(ctx, entry, kube.Result{Status: kube.Available}, nil)
	if !errors.Is(err, context.Canceled) || readEntry(t, store, entry.ID).Probe != entry.Probe {
		t.Fatalf("expected cancellation without history update, got %v", err)
	}
}
