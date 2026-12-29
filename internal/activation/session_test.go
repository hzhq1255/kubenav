package activation_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestRemovalRechecksSessionCountAndIdentity(t *testing.T) {
	home, store := managedNamespaceFixture(t, namespaceConfig("https://prod.invalid", "prod"), "1")
	t.Setenv("TMPDIR", home)
	r := activation.NewRuntime(home, store, "", "")
	data := namespaceConfig("https://dev.invalid", "dev")
	e := model.Entry{ID: strings.Repeat("2", 32), Name: "dev", Context: "sample"}
	e.Digest = storage.Digest(data)
	applyManaged(t, store, e, data)
	plan := func() activation.RemovalPlan {
		p, err := r.PlanRemoval(e.ID, ":"+store.Path(e.ID))
		if err != nil || len(p.Preview().References) != 1 {
			t.Fatalf("references: %v", err)
		}
		return p
	}
	stale := plan()
	l, err := r.Open("run", activation.SwitchTarget{ID: e.ID}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := stale.Commit(); err == nil {
		t.Fatal("deleted despite new session")
	}
	if plan().Preview().Copies != 1 {
		t.Fatal("missing active copy warning")
	}
	if err := r.Close(l); err != nil {
		t.Fatal(err)
	}
	stale = plan()
	e.Name = "renamed"
	applyManaged(t, store, e, data)
	if err := stale.Commit(); err == nil {
		t.Fatal("deleted renamed entry")
	}
	stale = plan()
	if _, err := r.SwitchDefault(activation.SwitchTarget{ID: e.ID}); err != nil {
		t.Fatal(err)
	}
	if err := stale.Commit(); err == nil {
		t.Fatal("deleted new default")
	}
	blocked, err := r.PlanRemoval(e.ID, "")
	if err == nil || blocked == nil || blocked.Commit() == nil {
		t.Fatal("blocked plan allowed deletion")
	}
	readManaged(t, store, e.ID)
}

func TestSwitchViewedRechecksTargetInBothScopes(t *testing.T) {
	home, store := managedNamespaceFixture(t, namespaceConfig("https://original.invalid", "prod"), "a")
	t.Setenv("TMPDIR", home)
	initial := strings.Repeat("a", 32)
	global := activation.NewRuntime(home, store, "", "")
	lease, err := global.Open("session", activation.SwitchTarget{ID: initial}, "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := global.Close(lease); err != nil {
			t.Error(err)
		}
	})
	child := activation.NewRuntime(home, store, lease.ID, lease.Path)
	readCopy := func() string {
		data, err := os.ReadFile(lease.Path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	before := readCopy()
	data := namespaceConfig("https://other.invalid", "prod")
	other := model.Entry{ID: strings.Repeat("b", 32), Name: "prod", Context: "sample", Digest: storage.Digest(data)}
	applyManaged(t, store, other, data)
	viewed := activation.ViewedTarget(other.ID, other.Name, other.Digest)
	if _, err := global.PrepareSwitch(viewed); err != nil {
		t.Fatal(err)
	}
	// 在准备和提交之间刷新同名的第二个条目，入口和副本都应保持原状。
	data = namespaceConfig("https://new.invalid", "prod")
	other.Digest = storage.Digest(data)
	applyManaged(t, store, other, data)
	reject := func(target activation.SwitchTarget, reason string) {
		t.Helper()
		for _, runtime := range []activation.Runtime{global, child} {
			if _, err := runtime.SwitchDefault(target); err == nil || !strings.Contains(err.Error(), reason) {
				t.Fatalf("expected %q, got %v", reason, err)
			}
			if opened, err := runtime.Open("session", target, "override"); err == nil {
				if runtime == global {
					_ = runtime.Close(opened)
				}
				t.Fatal("过期目标创建或替换了独立会话")
			} else if !strings.Contains(err.Error(), reason) {
				t.Fatalf("expected %q, got %v", reason, err)
			}
			if global.DefaultID() != initial || readCopy() != before {
				t.Fatal("拒绝切换后全局入口或副本已变化")
			}
		}
	}
	reject(viewed, "target changed")
	viewed = activation.ViewedTarget(other.ID, other.Name, other.Digest)
	other.Name = "renamed"
	applyManaged(t, store, other, data)
	reject(viewed, "target changed")
	viewed = activation.ViewedTarget(other.ID, other.Name, other.Digest)
	if err := store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: other, Delete: true}})
	}); err != nil {
		t.Fatal(err)
	}
	reject(viewed, "no longer exists")
	applyManaged(t, store, other, data)
	if _, err := child.SwitchDefault(viewed); err != nil || !strings.Contains(readCopy(), "new.invalid") || global.DefaultID() != initial {
		t.Fatalf("会话切换失败或影响全局：%v", err)
	}
	if _, err := global.SwitchDefault(viewed); err != nil || global.DefaultID() != other.ID {
		t.Fatalf("同名条目按 ID 切换失败：%v", err)
	}
}

func TestSessionReferencesAndFailedSwitch(t *testing.T) {
	data := strings.Replace(string(namespaceExecConfig("https://cluster.invalid")), "test-command-must-not-run", "./tools/auth", 1)
	data = strings.Replace(data, "cluster: {server:", "cluster: {certificate-authority: certs/ca.pem, server:", 1)
	home, store := managedNamespaceFixture(t, []byte(data), "a")
	t.Setenv("TMPDIR", home)
	id := strings.Repeat("a", 32)
	parent := activation.NewRuntime(home, store, "", "")
	l, err := parent.Open("run", activation.SwitchTarget{ID: id}, "team")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := parent.Close(l); err != nil {
			t.Error(err)
		}
	}()
	read := func() string {
		content, err := os.ReadFile(l.Path)
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	base := filepath.Dir(store.Path(id))
	before := read()
	for _, want := range []string{base + "/certs/ca.pem", base + "/./tools/auth", "namespace: team"} {
		if !strings.Contains(before, want) {
			t.Fatalf("missing reference %s", want)
		}
	}
	child := activation.NewRuntime(home, store, l.ID, l.Path)
	// 临时副本可提供候选和实时探测参数，但不能将探测记录写回源条目。
	active, managed, err := child.ReadActive(t.Context(), l.Path)
	if err != nil || managed != nil || active.Details.Namespace != "team" {
		t.Fatalf("probe inherited source identity: %v, %v", managed != nil, err)
	}
	local, err := child.LocalCandidates(l.Path)
	if err != nil || local.Current != "team" || local.Online {
		t.Fatalf("unexpected local candidates: %+v, %v", local, err)
	}
	if _, err := child.Open("session", activation.SwitchTarget{ID: id}, ""); err == nil {
		t.Fatal("shell nested in run")
	}
	if _, err := child.SwitchDefault(activation.SwitchTarget{ID: strings.Repeat("b", 32)}); err == nil {
		t.Fatal("accepted missing entry")
	}
	if _, err := parent.Open("run", activation.SwitchTarget{ID: id}, "Bad_Name"); err == nil {
		t.Fatal("accepted invalid namespace")
	}
	for _, marker := range []string{"", strings.Repeat("b", 32)} {
		conflict := activation.NewRuntime(home, store, marker, l.Path)
		for _, scope := range []string{"session", "run"} {
			if _, err := conflict.Open(scope, activation.SwitchTarget{ID: id}, ""); err == nil {
				t.Fatal("accepted conflicting copy")
			}
		}
		if _, err := conflict.SwitchDefault(activation.SwitchTarget{ID: id}); err == nil {
			t.Fatal("accepted conflicting switch")
		}
		if _, err := conflict.LocalCandidates(l.Path); err == nil {
			t.Fatal("offered writable namespace choices for conflicting copy")
		}
		if _, err := conflict.Switch(l.Path, "wrong"); err == nil {
			t.Fatal("changed namespace on conflicting copy")
		}
	}
	if before != read() || parent.DefaultID() != id {
		t.Fatal("failed switch changed active config")
	}
}
