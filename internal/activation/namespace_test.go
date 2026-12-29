package activation_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestNamespaceSelectionRejectsChangedContent(t *testing.T) {
	home, store := managedNamespaceFixture(t, namespaceConfig("https://prod.invalid", "original"), "1")
	t.Setenv("TMPDIR", home)
	parent := activation.NewRuntime(home, store, "", "")
	id := strings.Repeat("1", 32)
	for _, scope := range []string{"session", "global"} {
		t.Run(scope, func(t *testing.T) {
			r, env, path := parent, "", store.Path(id)
			if scope == "session" {
				l, err := parent.Open(scope, activation.SwitchTarget{ID: id}, "")
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := parent.Close(l); err != nil {
						t.Error(err)
					}
				}()
				env, path = l.Path, l.Path
				r = activation.NewRuntime(home, store, l.ID, l.Path)
			}
			menu, err := r.LocalCandidates(env)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.Switch(env, "concurrent"); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.CandidatesContext(context.Background(), env, time.Second, &menu.Target); err == nil || !strings.Contains(err.Error(), "re-run ns") {
				t.Fatalf("stale refresh: %v", err)
			}
			if _, err := r.SwitchSelected(env, "original", menu.Target); err == nil || !strings.Contains(err.Error(), "re-run ns") {
				t.Fatalf("stale commit: %v", err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
				t.Fatal("overwrote concurrent update")
			}
			fresh, err := r.LocalCandidates(env)
			if err != nil || fresh.Current != "concurrent" {
				t.Fatalf("reload: %v", err)
			}
			if _, err := r.SwitchSelected(env, "confirmed", fresh.Target); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNamespaceSwitchPersistsIntoManagedEntry(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "")
	entry := model.Entry{
		ID: strings.Repeat("a", 32), Name: "prod", Group: "grp", Description: "desc",
		Tags: []string{"prod"}, Context: "sample", Digest: storage.Digest(data),
		Source: model.Source{Kind: "local-file", Locator: "/sources/sample.yaml"},
		Probe:  model.Probe{Status: kube.Available, Version: "v1.33.7"},
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	namespaces := activation.NewNamespace(home, store)

	change, err := namespaces.Switch("", "team-a")
	if err != nil {
		t.Fatal(err)
	}
	if change != (activation.NamespaceChange{Name: "prod", ID: entry.ID, Namespace: "team-a"}) {
		t.Fatalf("change = %+v", change)
	}

	fresh, stored := readManaged(t, store, entry.ID)
	if fresh.ID != entry.ID || !fresh.SameMetadata(entry) || fresh.Source != entry.Source {
		t.Fatalf("切换改动了条目身份或元信息: %+v", fresh)
	}
	if fresh.Digest == entry.Digest || fresh.Digest != storage.Digest(stored) {
		t.Fatalf("digest = %s; want new digest matching stored data", fresh.Digest)
	}
	if fresh.Probe != entry.Probe {
		t.Fatalf("probe = %+v; want preserved %+v", fresh.Probe, entry.Probe)
	}
	_, details, err := kube.ParseManaged(stored, fresh.Context)
	if err != nil || details.Namespace != "team-a" {
		t.Fatalf("stored namespace = %q, %v; want team-a", details.Namespace, err)
	}
	current, err := environment.Current("")
	if err != nil || current.Managed == nil || current.Details.Namespace != "team-a" {
		t.Fatalf("当前生效配置 = %+v, %v; want managed entry in team-a", current, err)
	}

	// 切换到相同命名空间不重写配置，摘要保持不变。
	if _, err := namespaces.Switch("", "team-a"); err != nil {
		t.Fatal(err)
	}
	again, _ := readManaged(t, store, entry.ID)
	if again.Digest != fresh.Digest {
		t.Fatalf("重复切换改写了摘要: %s -> %s", fresh.Digest, again.Digest)
	}
}

func TestNamespaceSwitchRejectsUnmanagedConfig(t *testing.T) {
	home, store := namespaceFixture(t)
	namespaces := activation.NewNamespace(home, store)
	path := filepath.Join(home, "outside.yaml")
	original := testConfig("https://outside.example.invalid")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := namespaces.Switch(path, "team-a"); err == nil || !strings.Contains(err.Error(), "not a managed entry") {
		t.Fatalf("err = %v; want unmanaged refusal", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(original) {
		t.Fatal("unmanaged config was modified")
	}
}

func TestConcurrentDefaultSwitch(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "")
	entries := []model.Entry{}
	for _, name := range []string{"a", "b"} {
		entry := model.Entry{ID: strings.Repeat(name, 32), Name: name, Context: "sample", Digest: storage.Digest(data)}
		applyManaged(t, store, entry, data)
		entries = append(entries, entry)
	}
	start := make(chan struct{})
	done := make(chan error, len(entries))
	for _, entry := range entries {
		go func() {
			<-start
			_, err := activation.New(home, store).SwitchDefault(activation.SwitchTarget{ID: entry.ID})
			done <- err
		}()
	}
	close(start)
	for range entries {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	target, err := os.Readlink(filepath.Join(home, ".kube", "config"))
	if err != nil || (target != store.Path(entries[0].ID) && target != store.Path(entries[1].ID)) {
		t.Fatalf("unexpected default %q: %v", target, err)
	}
	for _, entry := range entries {
		got, err := os.ReadFile(store.Path(entry.ID))
		if err != nil || storage.Digest(got) != entry.Digest {
			t.Fatalf("config changed: %v", err)
		}
	}
}

func TestNamespaceSwitchRejectsInvalidName(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "")
	entry := model.Entry{
		ID: strings.Repeat("b", 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := activation.NewNamespace(home, store).Switch("", "Team_A"); err == nil {
		t.Fatal("非法命名空间未被拒绝")
	}
	fresh, _ := readManaged(t, store, entry.ID)
	if fresh.Digest != entry.Digest {
		t.Fatal("非法输入改写了配置")
	}
}

func TestNamespaceSwitchAdoptsRacingExternalEdit(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "")
	entry := model.Entry{
		ID: strings.Repeat("c", 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}

	racing := &racingStore{Store: store}
	racing.edit = func() {
		// 模拟其他进程在读取后、写入前直接改写受管文件，不更新目录摘要。
		updated := namespaceConfig("https://cluster.example.invalid", "elsewhere")
		if err := os.WriteFile(store.Path(entry.ID), updated, 0600); err != nil {
			t.Fatal(err)
		}
	}
	change, err := activation.NewNamespace(home, racing).Switch("", "team-a")
	if err != nil {
		t.Fatalf("switch err = %v; want adoption", err)
	}
	if change.Namespace != "team-a" {
		t.Fatalf("namespace = %q, want team-a", change.Namespace)
	}
	fresh, stored := readManaged(t, store, entry.ID)
	_, details, err := kube.ParseManaged(stored, fresh.Context)
	if err != nil || details.Namespace != "team-a" {
		t.Fatalf("命名空间 = %q, %v; want team-a", details.Namespace, err)
	}
	if fresh.Digest != storage.Digest(stored) {
		t.Fatal("接管后目录摘要未更新")
	}
}

func TestNamespaceAdoptsChangedManagedConfig(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "team-a")
	entry := model.Entry{
		ID: strings.Repeat("9", 32), Name: "alpha", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	// 模拟外部手改受管 YAML：内容仍合法，但目录记录中的摘要不再匹配。
	edited := namespaceConfig("https://cluster.example.invalid", "team-b")
	if err := os.WriteFile(store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	namespaces := activation.NewNamespace(home, store)
	if _, err := namespaces.LocalCandidates(""); err != nil {
		t.Fatalf("local candidates err = %v; want adoption", err)
	}
	if _, err := namespaces.Candidates("", time.Second); err != nil {
		t.Fatalf("candidates err = %v; want adoption", err)
	}
	// use 和 current 都应接管当前内容，而不是继续拒绝。
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatalf("use err = %v; want adoption", err)
	}
	current, err := environment.Current("")
	if err != nil || current.Managed == nil || current.Details.Namespace != "team-b" {
		t.Fatalf("current = %+v, %v; want managed entry with external namespace team-b", current, err)
	}

	change, err := namespaces.Switch("", "team-a")
	if err != nil || change.Namespace != "team-a" {
		t.Fatalf("switch = %+v, %v; want team-a", change, err)
	}
	fresh, stored := readManaged(t, store, entry.ID)
	_, details, err := kube.ParseManaged(stored, fresh.Context)
	if err != nil || details.Namespace != "team-a" {
		t.Fatalf("命名空间 = %q, %v; want team-a", details.Namespace, err)
	}
	if fresh.Digest != storage.Digest(stored) {
		t.Fatal("接管后目录摘要未更新")
	}

	// 真正库外配置仍按未受管拒绝。
	outside := filepath.Join(home, "outside.yaml")
	if err := os.WriteFile(outside, namespaceConfig("https://outside.example.invalid", "team-a"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := namespaces.Switch(outside, "team-a"); err == nil || !strings.Contains(err.Error(), "not a managed entry") {
		t.Fatalf("outside err = %v; want unmanaged refusal", err)
	}
}

func TestNamespaceCandidatesOnlineExactServerList(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/namespaces" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"kind":"NamespaceList","metadata":{},"items":[
			{"metadata":{"name":"zeta"}},{"metadata":{"name":"alpha"}}]}`)
	}))
	defer server.Close()

	home, store := namespaceFixture(t)
	// 库内其他条目的命名空间不得并入在线列表。
	for i, spec := range []struct{ id, namespace string }{
		{"d", "ns-a"}, {"e", "ns-b"},
	} {
		data := namespaceConfig(fmt.Sprintf("https://entries-%d.example.invalid", i), spec.namespace)
		entry := model.Entry{
			ID: strings.Repeat(spec.id, 32), Name: spec.id, Context: "sample", Digest: storage.Digest(data),
		}
		applyManaged(t, store, entry, data)
	}
	// 当前命名空间不在服务端列表中，也不得补在候选前面。
	data := namespaceConfig(server.URL, "team-a")
	entry := model.Entry{
		ID: strings.Repeat("a", 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}

	counted := &countingStore{Store: store}
	candidates, err := activation.NewNamespace(home, counted).Candidates("", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !candidates.Online || candidates.Reason != "" {
		t.Fatalf("candidates = %+v; want online without reason", candidates)
	}
	if want := "alpha,zeta"; strings.Join(candidates.Names, ",") != want {
		t.Fatalf("names = %v; want exactly %s", candidates.Names, want)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests = %d; want 1", requests.Load())
	}
	// 在线路径不扫描库内命名空间，只保留读取生效条目所需的一次事务。
	if counted.transactions != 1 {
		t.Fatalf("library transactions = %d; want 1", counted.transactions)
	}
}

func TestNamespaceCandidatesOfflineUnion(t *testing.T) {
	home, store := namespaceFixture(t)
	for i, spec := range []struct{ id, namespace string }{
		{"d", "ns-a"}, {"e", "ns-b"}, {"f", "ns-b"},
	} {
		data := namespaceConfig(fmt.Sprintf("https://entries-%d.example.invalid", i), spec.namespace)
		entry := model.Entry{
			ID: strings.Repeat(spec.id, 32), Name: spec.id, Context: "sample", Digest: storage.Digest(data),
		}
		applyManaged(t, store, entry, data)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	data := namespaceConfig("http://"+address, "live-ns")
	entry := model.Entry{
		ID: strings.Repeat("a", 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}

	candidates, err := activation.NewNamespace(home, store).Candidates("", 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if candidates.Online || candidates.Reason != kube.Network {
		t.Fatalf("candidates = %+v; want offline with reason %q", candidates, kube.Network)
	}
	if candidates.Current != "live-ns" {
		t.Fatalf("current = %q; want live-ns", candidates.Current)
	}
	want := "default,live-ns,ns-a,ns-b"
	if strings.Join(candidates.Names, ",") != want {
		t.Fatalf("names = %v; want %s", candidates.Names, want)
	}
}

func TestNamespaceLocalCandidatesOfflineUnion(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()

	home, store := namespaceFixture(t)
	for i, spec := range []struct{ id, namespace string }{
		{"d", "ns-a"}, {"e", "ns-b"}, {"f", "ns-b"},
	} {
		data := namespaceConfig(fmt.Sprintf("https://entries-%d.example.invalid", i), spec.namespace)
		entry := model.Entry{
			ID: strings.Repeat(spec.id, 32), Name: spec.id, Context: "sample", Digest: storage.Digest(data),
		}
		applyManaged(t, store, entry, data)
	}
	// 当前命名空间的服务器不可达，但本地候选不得尝试访问集群。
	data := namespaceConfig(server.URL, "live-ns")
	entry := model.Entry{
		ID: strings.Repeat("a", 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}

	candidates, err := activation.NewNamespace(home, store).LocalCandidates("")
	if err != nil {
		t.Fatal(err)
	}
	if candidates.Online || candidates.Reason != "" {
		t.Fatalf("candidates = %+v; want offline without reason", candidates)
	}
	if candidates.Current != "live-ns" {
		t.Fatalf("current = %q; want live-ns", candidates.Current)
	}
	want := "default,live-ns,ns-a,ns-b"
	if strings.Join(candidates.Names, ",") != want {
		t.Fatalf("names = %v; want %s", candidates.Names, want)
	}
	if requests.Load() != 0 {
		t.Fatalf("requests = %d; want none for local candidates", requests.Load())
	}
}

func TestNamespaceLocalCandidatesRejectsUnmanagedConfig(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	home, store := namespaceFixture(t)
	live := filepath.Join(home, "live.yaml")
	if err := os.WriteFile(live, namespaceConfig(server.URL, "team-a"), 0600); err != nil {
		t.Fatal(err)
	}

	counted := &countingStore{Store: store}
	candidates, err := activation.NewNamespace(home, counted).LocalCandidates(live)
	if err == nil || !strings.Contains(err.Error(), "not a managed entry") {
		t.Fatalf("err = %v; want unmanaged refusal", err)
	}
	if len(candidates.Names) != 0 || candidates.Current != "" || candidates.Online || candidates.Reason != "" {
		t.Fatalf("candidates = %+v; want zero value on unmanaged config", candidates)
	}
	if requests.Load() != 0 || counted.transactions != 0 {
		t.Fatalf("requests = %d, transactions = %d; want no work for unmanaged config", requests.Load(), counted.transactions)
	}
}

func TestNamespaceCandidatesContextCancellationStopsList(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
		want   error
	}{
		{"canceled", true, context.Canceled},
		{"deadline", false, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-started:
				default:
					close(started)
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			home, store := managedNamespaceFixture(t, namespaceConfig(server.URL, "team-a"), "d")

			ctx, cancel := context.WithCancel(context.Background())
			if !tc.cancel {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 300*time.Millisecond)
			}
			defer cancel()

			type result struct {
				candidates activation.NamespaceCandidates
				err        error
			}
			done := make(chan result, 1)
			go func() {
				candidates, err := activation.NewNamespace(home, store).CandidatesContext(ctx, "", 30*time.Second, nil)
				done <- result{candidates, err}
			}()
			<-started
			if tc.cancel {
				cancel()
			}
			select {
			case got := <-done:
				if !errors.Is(got.err, tc.want) {
					t.Fatalf("err = %v; want %v", got.err, tc.want)
				}
				// 取消或截止时间不得回退到离线候选。
				if len(got.candidates.Names) != 0 || got.candidates.Current != "" || got.candidates.Online || got.candidates.Reason != "" {
					t.Fatalf("candidates = %+v; want zero value when canceled", got.candidates)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("CandidatesContext did not stop after cancellation")
			}
		})
	}
}

func TestNamespaceCandidatesReason(t *testing.T) {
	t.Run("authentication", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"message":"secret-body-marker"}`)
		}))
		defer server.Close()
		home, store := managedNamespaceFixture(t, namespaceConfig(server.URL, "team-a"), "a")
		candidates, err := activation.NewNamespace(home, store).Candidates("", time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if candidates.Online || candidates.Reason != kube.Authentication {
			t.Fatalf("candidates = %+v; want reason %q", candidates, kube.Authentication)
		}
		if strings.Contains(candidates.Reason, "secret-body-marker") {
			t.Fatal("response body leaked into the reason")
		}
		if strings.Join(candidates.Names, ",") != "default,team-a" {
			t.Fatalf("names = %v; want offline union", candidates.Names)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer server.Close()
		home, store := managedNamespaceFixture(t, namespaceConfig(server.URL, "team-a"), "b")
		candidates, err := activation.NewNamespace(home, store).Candidates("", 150*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		if candidates.Online || candidates.Reason != kube.Timeout {
			t.Fatalf("candidates = %+v; want reason %q", candidates, kube.Timeout)
		}
	})

	t.Run("external authentication is not executed", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			requests.Add(1)
		}))
		defer server.Close()
		home, store := managedNamespaceFixture(t, namespaceExecConfig(server.URL), "c")
		candidates, err := activation.NewNamespace(home, store).Candidates("", time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if candidates.Online || candidates.Reason != kube.ExternalAuth {
			t.Fatalf("candidates = %+v; want reason %q", candidates, kube.ExternalAuth)
		}
		if requests.Load() != 0 {
			t.Fatalf("requests = %d; want none for external authentication", requests.Load())
		}
	})
}

func TestNamespaceCandidatesRejectsUnmanagedConfig(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	home, store := namespaceFixture(t)
	live := filepath.Join(home, "live.yaml")
	if err := os.WriteFile(live, namespaceConfig(server.URL, "team-a"), 0600); err != nil {
		t.Fatal(err)
	}

	counted := &countingStore{Store: store}
	candidates, err := activation.NewNamespace(home, counted).Candidates(live, time.Second)
	if err == nil || !strings.Contains(err.Error(), "not a managed entry") {
		t.Fatalf("err = %v; want unmanaged refusal", err)
	}
	if len(candidates.Names) != 0 || candidates.Online || candidates.Reason != "" {
		t.Fatalf("candidates = %+v; want zero value on unmanaged config", candidates)
	}
	if requests.Load() != 0 || counted.transactions != 0 {
		t.Fatalf("requests = %d, transactions = %d; want no work for unmanaged config", requests.Load(), counted.transactions)
	}
}

// countingStore 统计候选计算对受管库的访问次数。
type countingStore struct {
	storage.Store
	transactions int
}

func (s *countingStore) InTransaction(fn func(storage.Transaction) error) error {
	s.transactions++
	return s.Store.InTransaction(fn)
}

// managedNamespaceFixture 写入并切换到单个受管条目，返回其生效配置所在的 HOME。
func managedNamespaceFixture(t *testing.T, data []byte, id string) (string, storage.Store) {
	t.Helper()
	home, store := namespaceFixture(t)
	entry := model.Entry{
		ID: strings.Repeat(id, 32), Name: "prod", Context: "sample", Digest: storage.Digest(data),
	}
	applyManaged(t, store, entry, data)
	if _, err := activation.New(home, store).SwitchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	return home, store
}

// racingStore 在指定的事务调用前执行一次外部改写，用于测试读取与写入之间的窗口。
type racingStore struct {
	storage.Store
	edit  func()
	calls int
}

func (s *racingStore) InTransaction(fn func(storage.Transaction) error) error {
	s.calls++
	if s.calls == 2 && s.edit != nil {
		s.edit()
	}
	return s.Store.InTransaction(fn)
}

func namespaceFixture(t *testing.T) (string, storage.Store) {
	t.Helper()
	home := t.TempDir()
	store, err := storage.New(filepath.Join(home, "library"))
	if err != nil {
		t.Fatal(err)
	}
	return home, store
}

func applyManaged(t *testing.T, store storage.Store, entry model.Entry, data []byte) {
	t.Helper()
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: data}})
	}); err != nil {
		t.Fatal(err)
	}
}

func readManaged(t *testing.T, store storage.Store, id string) (model.Entry, []byte) {
	t.Helper()
	var entry model.Entry
	var data []byte
	err := store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		for _, item := range entries {
			if item.ID != id {
				continue
			}
			entry = item
			data, err = tx.Read(item)
			return err
		}
		return fmt.Errorf("entry %s not found", id)
	})
	if err != nil {
		t.Fatal(err)
	}
	return entry, data
}

func namespaceExecConfig(server string) []byte {
	return []byte(fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: sample
clusters:
- name: sample
  cluster: {server: %s}
contexts:
- name: sample
  context: {cluster: sample, user: exec-user}
users:
- name: exec-user
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1
      interactiveMode: Never
      command: test-command-must-not-run
`, server))
}

func namespaceConfig(server, namespace string) []byte {
	context := "cluster: sample"
	if namespace != "" {
		context += ", namespace: " + namespace
	}
	return []byte(fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: sample
clusters:
- name: sample
  cluster: {server: %s}
contexts:
- name: sample
  context: {%s}
`, server, context))
}

func TestRemoveAdoptsExternalEdit(t *testing.T) {
	home, store := namespaceFixture(t)
	alphaData := namespaceConfig("https://a.example.invalid", "default")
	betaData := namespaceConfig("https://b.example.invalid", "ns-b")
	alpha := model.Entry{ID: strings.Repeat("8", 32), Name: "alpha", Context: "sample", Digest: storage.Digest(alphaData)}
	beta := model.Entry{ID: strings.Repeat("7", 32), Name: "beta", Context: "sample", Digest: storage.Digest(betaData)}
	applyManaged(t, store, alpha, alphaData)
	applyManaged(t, store, beta, betaData)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: beta.ID}); err != nil {
		t.Fatal(err)
	}
	edited := namespaceConfig("https://a.example.invalid", "team-a")
	if err := os.WriteFile(store.Path(alpha.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	plan, err := environment.PlanRemoval(alpha.ID, "")
	if err != nil {
		t.Fatalf("plan err = %v; want adoption", err)
	}
	if err := plan.Commit(); err != nil {
		t.Fatalf("commit err = %v; want deletion", err)
	}
	if _, err := os.Stat(store.Path(alpha.ID)); !os.IsNotExist(err) {
		t.Fatalf("alpha file still exists: %v", err)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].ID != beta.ID {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("删除后目录不正确: %v", err)
	}
}

func TestPrepareSwitchAdoptsExternalEdit(t *testing.T) {
	home, store := namespaceFixture(t)
	data := namespaceConfig("https://cluster.example.invalid", "default")
	entry := model.Entry{ID: strings.Repeat("6", 32), Name: "alpha", Context: "sample", Digest: storage.Digest(data)}
	applyManaged(t, store, entry, data)
	edited := namespaceConfig("https://cluster.example.invalid", "team-a")
	if err := os.WriteFile(store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	environment := activation.New(home, store)
	adopted, err := environment.PrepareSwitch(activation.SwitchTarget{ID: entry.ID})
	if err != nil || !adopted {
		t.Fatalf("prepare = %v, %v; want adoption", adopted, err)
	}
	adopted, err = environment.PrepareSwitch(activation.SwitchTarget{ID: entry.ID})
	if err != nil || adopted {
		t.Fatalf("second prepare = %v, %v; want no adoption", adopted, err)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if entries[0].Digest != storage.Digest(edited) {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("摘要未接管: %v", err)
	}
}
