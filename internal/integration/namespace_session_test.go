package integration_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/wiring"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

type menuConfirmation func()

func (confirm menuConfirmation) Read(p []byte) (int, error) {
	confirm()
	return copy(p, "\n"), io.EOF
}

func TestNumberedNamespaceRejectsStaleCopy(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("TMPDIR", env.Home)
	for _, name := range []string{"alpha", "beta"} {
		path := filepath.Join(env.Home, name+".yaml")
		data := strings.Replace(commandtest.Config("https://"+name+".invalid", "test"), "namespace: team", "namespace: team-"+name, 1)
		data = strings.Replace(data, `user: {token: "test"}`, `user: {exec: {command: unused, apiVersion: client.authentication.k8s.io/v1, interactiveMode: Never}}`, 1)
		clitest.Put(t, path, data)
		invoke(t, "y\n", "import", "--no-edit", path)
	}
	invoke(t, "", "use", "alpha")
	a := wiring.Bind(env.Home, env.Store).Runtime
	id := a.DefaultID()
	l, err := a.Open("run", activation.SwitchTarget{ID: id}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := a.Close(l); err != nil {
			t.Error(err)
		}
	}()
	t.Setenv("KUBENAV_SESSION", l.ID)
	t.Setenv("KUBECONFIG", l.Path)
	var out, diag bytes.Buffer
	var switched []byte
	// Peek 先拿到编号；读取该行的换行符时，另一调用已在同一副本切换。
	in := io.MultiReader(strings.NewReader("2"), menuConfirmation(func() {
		if !strings.Contains(diag.String(), "2. * team-alpha") {
			t.Fatalf("unexpected menu: %s", diag.String())
		}
		invoke(t, "", "use", "beta")
		switched, err = os.ReadFile(l.Path)
		if err != nil {
			t.Fatal(err)
		}
	}))
	code := commands.Execute([]string{"ns"}, in, &out, &diag)
	after, err := os.ReadFile(l.Path)
	if err != nil || code != 1 || !strings.Contains(diag.String(), "re-run ns") || out.Len() != 0 || !bytes.Equal(after, switched) || a.DefaultID() != id {
		t.Fatalf("stale selection: status=%d, %s %s, read=%v", code, out.String(), diag.String(), err)
	}
	if got := invoke(t, "", "current", "--get-namespace"); got != "team-beta\n" {
		t.Fatal(got)
	}
}
