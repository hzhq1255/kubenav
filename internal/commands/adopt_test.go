package commands

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestUseWarnsWhenAdoptingExternalChange(t *testing.T) {
	env := commandtest.Isolate(t)
	contents := []byte(`apiVersion: v1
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
`)
	entry := model.Entry{
		ID: strings.Repeat("e", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest(contents),
	}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: contents}})
	}); err != nil {
		t.Fatal(err)
	}

	first, err := attempt("", "use", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(first, "Config changed") {
		t.Fatalf("首次切换不应提示接管: %q", first)
	}

	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.Store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}
	second, err := attempt("", "use", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second, "Config changed; switching will use the current file.") {
		t.Fatalf("接管切换缺少提示: %q", second)
	}
	if !strings.Contains(second, "Switched global default: alpha") {
		t.Fatalf("切换未完成: %q", second)
	}
}

func TestUseByFullIDReportsAdoption(t *testing.T) {
	env := commandtest.Isolate(t)
	contents := []byte(`apiVersion: v1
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
`)
	entry := model.Entry{
		ID: strings.Repeat("f", 32), Name: "alpha", Context: "ctx-a",
		Digest: storage.Digest(contents),
	}
	if err := env.Store.InTransaction(func(tx storage.Transaction) error {
		return tx.Apply([]storage.Change{{Entry: entry, Data: contents}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.Store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	a := testApp(env, locale.English)
	var output bytes.Buffer
	a.console.Out = &output
	a.out = &output
	if err := a.executeCobra([]string{"use", entry.ID}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Config changed; switching will use the current file.") {
		t.Fatalf("use 按完整 ID 切换时缺少外改提示: %q", output.String())
	}
}
