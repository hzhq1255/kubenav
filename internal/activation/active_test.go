package activation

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
	"github.com/hzhq1255/kubenav/internal/probe"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const activeYAML = `apiVersion: v1
kind: Config
current-context: shared
clusters:
- name: c
  cluster: {server: https://example.invalid}
users:
- name: u
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: must-not-run
      env: [{name: TEST_TOKEN, value: synthetic-a}]
contexts:
- name: shared
  context: {cluster: c, user: u}
`

func activeFixture(t *testing.T) (activation, storage.Store, string, string) {
	t.Helper()
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Repeat("a", 32), strings.Repeat("b", 32)
	if err := store.InTransaction(func(tx storage.Transaction) error {
		var changes []storage.Change
		for _, id := range []string{a, b} {
			entry := model.Entry{ID: id, Name: id[:1], Context: "shared", Digest: storage.Digest([]byte(activeYAML))}
			changes = append(changes, storage.Change{Entry: entry, Data: []byte(activeYAML)})
		}
		return tx.Apply(changes)
	}); err != nil {
		t.Fatal(err)
	}
	w := newActivation(home, store)
	if _, err := w.SwitchDefault(SwitchTarget{ID: a}); err != nil {
		t.Fatal(err)
	}
	return w, store, a, b
}

type waitingReader struct {
	activation
	defaultWait chan struct{}
}

func (r waitingReader) ReadActive(ctx context.Context, env string) (kube.Active, *model.Entry, error) {
	if r.defaultWait != nil {
		close(r.defaultWait)
	}
	return r.activation.ReadActive(ctx, env)
}

type waitingLibrary struct {
	storage.Store
	wait chan struct{}
}

func (s waitingLibrary) InTransaction(fn func(storage.Transaction) error) error {
	close(s.wait)
	return s.Store.InTransaction(fn)
}

func TestProbeCurrentCanceledBeforeAdoption(t *testing.T) {
	for _, stage := range []string{"default-lock", "library-lock", "after-load"} {
		t.Run(stage, func(t *testing.T) {
			w, store, id, _ := activeFixture(t)
			history := model.Probe{Time: time.Unix(1700000000, 0).UTC(), Status: kube.Available, Version: "v1.30.0", Outcome: model.ProbePassed}
			if err := store.InTransaction(func(tx storage.Transaction) error {
				entry, err := environment.Find(tx, id)
				if err != nil {
					return err
				}
				entry.Probe = history
				return tx.Apply([]storage.Change{{Entry: entry}})
			}); err != nil {
				t.Fatal(err)
			}
			edit := strings.Replace(activeYAML, "synthetic-a", "synthetic-new", 1)
			if err := os.WriteFile(store.Path(id), []byte(edit), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			wait, done := make(chan struct{}), make(chan error, 1)
			reader := waitingReader{activation: w}
			lock := w.defaultLock
			loaded := false
			reader.loader = afterLoad{w.loader, func() error {
				loaded = true
				if stage == "after-load" {
					cancel()
					close(wait)
				}
				return nil
			}}
			switch stage {
			case "default-lock":
				reader.defaultWait = wait
			case "library-lock":
				lock = store.WithLock
				reader.store = waitingLibrary{store, wait}
			case "after-load":
				lock = func(fn func() error) error { return fn() }
			}
			if err := lock(func() error {
				go func() {
					_, err := probe.New(store, reader).ProbeCurrent(ctx, "", time.Second)
					done <- err
				}()
				select {
				case <-wait:
					cancel()
					return nil
				case <-time.After(5 * time.Second):
					return errors.New("probe did not reach cancellation point")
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
				t.Fatal("canceled probe did not return")
			}
			if loaded != (stage == "after-load") {
				t.Errorf("unexpected loader invocation: loaded=%v", loaded)
			}
			if err := store.InTransaction(func(tx storage.Transaction) error {
				got, err := environment.Find(tx, id)
				if got.Digest != storage.Digest([]byte(activeYAML)) || got.Probe != history {
					t.Errorf("canceled probe changed digest or history: %+v", got.Probe)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type afterLoad struct {
	kube.EffectiveLoader
	change func() error
}

func (l afterLoad) CurrentBound(path, env string, targets map[string]string) (kube.Active, error) {
	active, err := l.EffectiveLoader.CurrentBound(path, env, targets)
	if err != nil {
		return kube.Active{}, err
	}
	return active, l.change()
}

type beforeDigestReadStore struct {
	activationStore
	change func() error
}

func (s beforeDigestReadStore) InTransaction(run func(storage.Transaction) error) error {
	return s.activationStore.InTransaction(func(tx storage.Transaction) error {
		return run(beforeDigestReadTx{tx, s.change})
	})
}

type beforeDigestReadTx struct {
	storage.Transaction
	change func() error
}

func (tx beforeDigestReadTx) Read(entry model.Entry) ([]byte, error) {
	if err := tx.change(); err != nil {
		return nil, err
	}
	return tx.Transaction.Read(entry)
}

func TestNamespaceRejectsChangedDigestOnReread(t *testing.T) {
	w, store, id, _ := activeFixture(t)
	changed := strings.Replace(activeYAML, "example.invalid", "changed.invalid", 1)
	// 接管校验已结束，外部编辑器恰好在按摘要读取原件前写入。
	w.store = beforeDigestReadStore{w.store, func() error {
		return os.WriteFile(store.Path(id), []byte(changed), 0600)
	}}
	got, err := w.Candidates("", time.Second)
	if err == nil || !strings.Contains(err.Error(), "managed config digest mismatch") ||
		len(got.Names) != 0 || got.Online || got.Target != (NamespaceTarget{}) {
		t.Fatalf("原件已变化，候选应在查询前被拒绝: %v", err)
	}
	if data, err := os.ReadFile(store.Path(id)); err != nil || string(data) != changed {
		t.Fatal("读取失败后不得覆盖外部修改")
	}
}

func TestNamespaceRejectsMixedSnapshot(t *testing.T) {
	for _, mode := range []string{"local", "online"} {
		t.Run(mode, func(t *testing.T) {
			w, store, id, _ := activeFixture(t)
			changed := strings.Replace(activeYAML, "example.invalid", "changed.invalid", 1)
			w.loader = afterLoad{w.loader, func() error {
				return os.WriteFile(store.Path(id), []byte(changed), 0600)
			}}
			var err error
			if mode == "local" {
				_, err = w.LocalCandidates("")
			} else {
				_, err = w.Candidates("", time.Second)
			}
			if !errors.Is(err, errNamespaceChanged) {
				t.Errorf("候选绑定了不同版本的配置: %v", err)
			}
			if data, err := os.ReadFile(store.Path(id)); err != nil || string(data) != changed {
				t.Fatal("拒绝候选时不得覆盖外部修改")
			}
		})
	}
}

func TestReadActiveRejectsRetargetedOrigin(t *testing.T) {
	for _, mode := range []string{"default", "multi", "different-credentials"} {
		t.Run(mode, func(t *testing.T) {
			w, store, _, b := activeFixture(t)
			env := ""
			if mode == "multi" {
				env = w.defaultPath() + string(os.PathListSeparator) + store.Path(b)
			}
			// 默认用相同 YAML 区分来源；凭据不同的用例还要确保没有接管 B 的改动。
			if mode == "different-credentials" {
				other := strings.Replace(activeYAML, "synthetic-a", "synthetic-b", 1)
				if err := os.WriteFile(store.Path(b), []byte(other), 0600); err != nil {
					t.Fatal(err)
				}
			}
			w.loader = afterLoad{w.loader, func() error {
				return replaceDefault(w.defaultPath(), store.Path(b))
			}}
			// 即便回归到旧逻辑，合成 exec 配置也会在发起网络请求前被拒绝。
			result, err := probe.New(store, w).ProbeCurrent(t.Context(), env, time.Second)
			if !errors.Is(err, ErrSourceChanged) || result.ID != "" || result.Status != "" {
				t.Fatalf("retargeted origin: id=%q status=%q err=%v", result.ID, result.Status, err)
			}
			if err := store.InTransaction(func(tx storage.Transaction) error {
				entries, err := tx.List()
				for _, entry := range entries {
					if entry.Digest != storage.Digest([]byte(activeYAML)) || entry.Probe != (model.Probe{}) {
						t.Errorf("retargeted origin changed %s", entry.Name)
					}
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type transientSwitch struct {
	kube.EffectiveLoader
	a, b string
}

func (l transientSwitch) CurrentBound(path, env string, targets map[string]string) (kube.Active, error) {
	if err := replaceDefault(path, l.b); err != nil {
		return kube.Active{}, err
	}
	active, err := l.EffectiveLoader.CurrentBound(path, env, targets)
	if restoreErr := replaceDefault(path, l.a); restoreErr != nil {
		return kube.Active{}, restoreErr
	}
	return active, err
}

func TestReadActiveBindsOriginalTargetDuringLoad(t *testing.T) {
	w, store, a, b := activeFixture(t)
	other := strings.Replace(activeYAML, "example.invalid", "other.invalid", 1)
	if err := os.WriteFile(store.Path(b), []byte(other), 0600); err != nil {
		t.Fatal(err)
	}
	w.loader = transientSwitch{w.loader, store.Path(a), store.Path(b)}
	active, entry, err := w.ReadActive(t.Context(), "")
	if err != nil || entry == nil || entry.ID != a || active.Details.Server != "https://example.invalid" ||
		active.Origins[0] != w.defaultPath() || !active.MatchesManaged([]byte(activeYAML)) {
		t.Fatalf("loaded configuration does not match original entry: %v", err)
	}
}

type failingAdoption struct {
	storage.Transaction
	readErr, applyErr error
}

func (tx failingAdoption) ReadCurrent(entry model.Entry) ([]byte, error) {
	if tx.readErr != nil {
		return nil, tx.readErr
	}
	return tx.Transaction.ReadCurrent(entry)
}

func (tx failingAdoption) Apply([]storage.Change) error { return tx.applyErr }

type adoptionStore struct {
	storage.Store
	readErr, applyErr error
}

func (s adoptionStore) InTransaction(fn func(storage.Transaction) error) error {
	return s.Store.InTransaction(func(tx storage.Transaction) error {
		return fn(failingAdoption{tx, s.readErr, s.applyErr})
	})
}

func TestReadActiveReportsAdoptionFailureButCurrentStillDisplays(t *testing.T) {
	w, store, a, _ := activeFixture(t)
	if err := os.WriteFile(store.Path(a), []byte(activeYAML+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("injected adoption failure")
	for name, broken := range map[string]adoptionStore{
		"read":  {Store: store, readErr: failure},
		"apply": {Store: store, applyErr: failure},
	} {
		t.Run(name, func(t *testing.T) {
			w.store = broken
			if _, entry, err := w.ReadActive(t.Context(), ""); !errors.Is(err, failure) || entry != nil {
				t.Errorf("claimed=%v err=%v; want adoption failure", entry != nil, err)
			}
			current, err := w.Current("")
			if err != nil || current.Managed != nil || current.Details.Context != "shared" {
				t.Fatalf("current lost effective context: %v", err)
			}
		})
	}
}

func TestReadActiveChecksManagedOriginsAfterExternalContext(t *testing.T) {
	w, store, _, b := activeFixture(t)
	outside := filepath.Join(t.TempDir(), "outside")
	const contextOnly = `apiVersion: v1
kind: Config
current-context: external
contexts:
- name: external
  context: {cluster: c, user: u}
`
	if err := os.WriteFile(outside, []byte(contextOnly), 0600); err != nil {
		t.Fatal(err)
	}
	env := outside + string(os.PathListSeparator) + w.defaultPath()
	active, entry, err := w.ReadActive(t.Context(), env)
	if err != nil || entry != nil || len(active.Origins) != 3 || active.Origins[0] != outside ||
		active.Origins[1] != w.defaultPath() || active.Origins[2] != w.defaultPath() {
		t.Fatalf("stable mixed sources: claimed=%v err=%v", entry != nil, err)
	}
	w.loader = afterLoad{w.loader, func() error {
		return replaceDefault(w.defaultPath(), store.Path(b))
	}}
	if _, entry, err := w.ReadActive(t.Context(), env); !errors.Is(err, ErrSourceChanged) || entry != nil {
		t.Fatalf("retargeted mixed sources: claimed=%v err=%v", entry != nil, err)
	}
}

func TestReadActiveDoesNotClaimExternalOrigin(t *testing.T) {
	w, store, a, _ := activeFixture(t)
	path := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(path, []byte(activeYAML), 0600); err != nil {
		t.Fatal(err)
	}
	for _, env := range []string{path, path + string(os.PathListSeparator) + store.Path(a)} {
		active, entry, err := w.ReadActive(t.Context(), env)
		if err != nil || entry != nil || active.Details.Context != "shared" {
			t.Fatalf("external origin: claimed=%v err=%v", entry != nil, err)
		}
	}
}
