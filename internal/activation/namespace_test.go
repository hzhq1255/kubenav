package activation_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
