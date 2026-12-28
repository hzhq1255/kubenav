package probe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"k8s.io/client-go/tools/clientcmd/api"
)

type waitingStore struct {
	storage.Store
	waiting chan struct{}
}

func (s waitingStore) InTransaction(fn func(storage.Transaction) error) error {
	close(s.waiting)
	return s.Store.InTransaction(fn)
}

func TestProbeEntryCanceledWhileWaitingForLibraryLock(t *testing.T) {
	store, entry := probeFixture(t)
	entry.Probe = model.Probe{Time: time.Unix(1700000000, 0).UTC(), Status: kube.Available, Version: "v1.30.0", Outcome: model.ProbePassed}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(contents, "token: t", "token: newer", 1)
	if err := os.WriteFile(store.Path(entry.ID), []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waiting := make(chan struct{})
	done := make(chan error, 1)
	called := false
	o := observation{store: waitingStore{store, waiting}, prober: inspectRequest(func(*api.Config) { called = true })}
	if err := store.WithLock(func() error {
		go func() {
			_, err := o.ProbeEntry(ctx, entry.ID, time.Second)
			done <- err
		}()
		select {
		case <-waiting:
			cancel()
			return nil
		case <-time.After(5 * time.Second):
			return errors.New("probe did not reach library lock")
		}
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("probe error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("probe did not return after lock release")
	}
	got := readEntry(t, store, entry.ID)
	if called || got.Digest != entry.Digest || got.Probe != entry.Probe {
		t.Fatalf("called=%v digest changed=%v history=%+v", called, got.Digest != entry.Digest, got.Probe)
	}
}

type activeFunc func(context.Context, string) (kube.Active, *model.Entry, error)

func (f activeFunc) ReadActive(ctx context.Context, env string) (kube.Active, *model.Entry, error) {
	return f(ctx, env)
}

type inspectRequest func(*api.Config)

func (f inspectRequest) Probe(_ context.Context, cfg *api.Config, _ time.Duration) kube.Result {
	f(cfg)
	return kube.Result{Status: kube.Available, Identity: kube.Verified}
}

func TestProbeCurrentRejectsHistoryForDifferentCredentials(t *testing.T) {
	store, entry := probeFixture(t)
	path := store.Path(entry.ID)
	edited := []byte(strings.Replace(contents, "token: t", "token: newer", 1))
	reader := activeFunc(func(ctx context.Context, env string) (kube.Active, *model.Entry, error) {
		active, err := kube.NewEffectiveLoader().Current("", env)
		if err != nil {
			return kube.Active{}, nil, err
		}
		// 模拟生效配置加载后、认领前，外部工具替换相同 context 的凭据。
		if err := os.WriteFile(path, edited, 0600); err != nil {
			return kube.Active{}, nil, err
		}
		err = store.InTransaction(func(tx storage.Transaction) error {
			var err error
			entry, _, _, err = environment.ReconcileContext(ctx, tx, entry)
			return err
		})
		return active, &entry, err
	})
	requestedA := false
	o := observation{store: store, active: reader, prober: inspectRequest(func(cfg *api.Config) {
		requestedA = cfg.AuthInfos["u"].Token == "t"
	})}
	got, err := o.ProbeCurrent(t.Context(), path, time.Second)
	saved := readEntry(t, store, entry.ID)
	if !requestedA || got.Status != kube.Available || got.ID != entry.ID || !errors.Is(err, ErrConfigChanged) ||
		saved.Digest != storage.Digest(edited) || saved.Probe != (model.Probe{}) {
		t.Fatalf("requested A=%v status=%q err=%v saved history=%+v", requestedA, got.Status, err, saved.Probe)
	}
}

func TestProbeRelativeReferencesUseOriginalDirectory(t *testing.T) {
	for _, mode := range []string{"managed", "link", "multi"} {
		t.Run(mode, func(t *testing.T) { checkProbeReferences(t, mode) })
	}
}

func checkProbeReferences(t *testing.T, mode string) {
	data := strings.NewReplacer(
		"token: t", "tokenFile: token",
		"a.example.invalid}", "a.example.invalid, certificate-authority: ca}",
	).Replace(contents)
	store, entry := probeFixtureWithConfig(t, data)
	path := store.Path(entry.ID)
	link := filepath.Join(t.TempDir(), "config")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	t.Chdir(cwd)
	for dir, label := range map[string]string{cwd: "cwd", filepath.Dir(path): "managed", filepath.Dir(link): "link"} {
		for _, file := range []string{"token", "ca"} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(label+"-"+file), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	reader := activeFunc(func(_ context.Context, env string) (kube.Active, *model.Entry, error) {
		active, err := kube.NewEffectiveLoader().CurrentBound(link, env, map[string]string{link: path, path: path})
		item := readEntry(t, store, entry.ID)
		return active, &item, err
	})
	expected := "link"
	if mode == "managed" {
		expected = "managed"
	}
	called := false
	o := observation{store: store, active: reader, prober: inspectRequest(func(cfg *api.Config) {
		called = true
		for file, ref := range map[string]string{"token": cfg.AuthInfos["u"].TokenFile, "ca": cfg.Clusters["c"].CertificateAuthority} {
			got, err := os.ReadFile(ref)
			if err != nil || string(got) != expected+"-"+file {
				t.Errorf("%s reference did not use %s directory", file, expected)
			}
		}
	})}
	var err error
	if mode == "managed" {
		_, err = o.ProbeEntry(t.Context(), entry.ID, time.Second)
	} else {
		env := ""
		if mode == "multi" {
			other := filepath.Join(t.TempDir(), "extra")
			if err := os.WriteFile(other, []byte(strings.ReplaceAll(contents, "ctx-a", "ctx-b")), 0600); err != nil {
				t.Fatal(err)
			}
			env = strings.Join([]string{link, path, other}, string(os.PathListSeparator))
		}
		_, err = o.ProbeCurrent(t.Context(), env, time.Second)
	}
	if !called || err != nil || readEntry(t, store, entry.ID).Probe.Outcome != model.ProbePassed {
		t.Fatalf("called=%v err=%v; want saved probe", called, err)
	}
}
