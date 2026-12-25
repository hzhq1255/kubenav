package terminal

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/catalog"
	"github.com/hzhq1255/kubenav/internal/commands/activation"
	"github.com/hzhq1255/kubenav/internal/library"
	"github.com/hzhq1255/kubenav/internal/terminal/locale"
)

func TestUseWarnsWhenAdoptingExternalChange(t *testing.T) {
	env := isolate(t)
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
	entry := catalog.Entry{
		ID: strings.Repeat("e", 32), Name: "alpha", Context: "ctx-a",
		Digest: library.Digest(contents),
	}
	if err := env.store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: entry, Data: contents}})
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
	if err := os.WriteFile(env.store.Path(entry.ID), edited, 0600); err != nil {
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

func TestSwitchDefaultReportsAdoptionForTUI(t *testing.T) {
	env := isolate(t)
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
	entry := catalog.Entry{
		ID: strings.Repeat("f", 32), Name: "alpha", Context: "ctx-a",
		Digest: library.Digest(contents),
	}
	if err := env.store.With(func(tx *library.Session) error {
		return tx.Apply([]library.Change{{Entry: entry, Data: contents}})
	}); err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(contents, []byte("namespace: default"), []byte("namespace: team-b"), 1)
	if err := os.WriteFile(env.store.Path(entry.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	a := testApp(env, locale.English)
	var output bytes.Buffer
	a.console.out = &output
	a.out = &output
	if err := a.switchDefault(activation.SwitchTarget{ID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Config changed; switching will use the current file.") {
		t.Fatalf("TUI 切换输出缺少提示: %q", output.String())
	}
}
