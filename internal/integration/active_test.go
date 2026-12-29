package integration_test

import (
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestCurrentWaitsForAtomicDefaultSwitch(t *testing.T) {
	env := commandtest.Isolate(t)
	for _, name := range []string{"first", "second"} {
		source := filepath.Join(env.Home, name)
		clitest.Put(t, source, commandtest.Config("https://"+name+".example.invalid", "test-only"))
		invoke(t, "y\n", "import", "--no-edit", source)
	}
	invoke(t, "", "use", "first")
	all := commandtest.Entries(t, env.Store)
	second := all[slices.IndexFunc(all, func(entry model.Entry) bool { return entry.Name == "second" })]
	type outcome struct {
		out  string
		code int
	}
	done := make(chan outcome, 1)
	if err := storage.Lock(filepath.Join(env.Home, ".kswitch-default.guard"), func() error {
		go func() {
			out, code := execute("", "current")
			done <- outcome{out, code}
		}()
		select {
		case result := <-done:
			return fmt.Errorf("current returned before default was stable: %v\n%s", result.code, result.out)
		case <-time.After(75 * time.Millisecond):
		}
		link := filepath.Join(env.Home, ".kube", "next")
		if err := os.Symlink(env.Store.Path(second.ID), link); err != nil {
			return err
		}
		return os.Rename(link, filepath.Join(env.Home, ".kube", "config"))
	}); err != nil {
		t.Fatal(err)
	}
	result := <-done
	if result.code != 0 || !strings.Contains(result.out, "Managed entry: second") || !strings.Contains(result.out, second.ID) ||
		!strings.Contains(result.out, "https://second.example.invalid") {
		t.Fatalf("mismatched active entry: %v\n%s", result.code, result.out)
	}
}

func TestCurrentProbeRetainsIdentityAcrossSwitch(t *testing.T) {
	env := commandtest.Isolate(t)
	waiting, release := make(chan struct{}), make(chan struct{})
	var finish sync.Once
	unblock := func() { finish.Do(func() { close(release) }) }
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			fmt.Fprint(w, `{"gitVersion":"v1.35.0"}`)
			return
		}
		close(waiting)
		select {
		case <-release:
			w.WriteHeader(201)
			fmt.Fprint(w, `{"kind":"SelfSubjectReview","status":{"userInfo":{"username":"test-user"}}}`)
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer unblock()
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	first := filepath.Join(env.Home, "first")
	second := filepath.Join(env.Home, "second")
	clitest.Put(t, first, strings.Replace(commandtest.Config(server.URL, "test-first"), "}\nusers:", ", certificate-authority-data: "+ca+"}\nusers:", 1))
	clitest.Put(t, second, commandtest.Config("https://second.example.invalid", "test-second"))
	invoke(t, "y\n", "import", "--no-edit", first)
	invoke(t, "y\n", "import", "--no-edit", second)
	invoke(t, "", "use", "first")
	probed := make(chan int, 1)
	go func() {
		_, code := execute("", "probe")
		probed <- code
	}()
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("current probe did not reach the original API")
	}
	invoke(t, "", "use", "second")
	unblock()
	if code := <-probed; code != 0 {
		t.Fatalf("probe exit %d", code)
	}
	for _, entry := range commandtest.Entries(t, env.Store) {
		if (entry.Name == "first" && entry.Probe.Status != kube.Available) ||
			(entry.Name == "second" && !entry.Probe.Time.IsZero()) {
			t.Fatal("probe result was associated with the wrong generation")
		}
	}
}

func TestSymlinkParentTraversalDoesNotAssignManagedIdentity(t *testing.T) {
	env := commandtest.Isolate(t)
	managed := filepath.Join(env.Home, "source")
	clitest.Put(t, managed, commandtest.Config("https://managed.example.invalid", "test-managed"))
	invoke(t, "y\n", "import", "--no-edit", managed)
	before := commandtest.Entries(t, env.Store)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			fmt.Fprint(w, `{"gitVersion":"v1.35.0"}`)
		} else {
			w.WriteHeader(201)
			fmt.Fprint(w, `{"kind":"SelfSubjectReview","status":{"userInfo":{"username":"test-user"}}}`)
		}
	}))
	defer server.Close()
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	other := filepath.Join(env.Home, "outside")
	clitest.Put(t, filepath.Join(other, "configs", before[0].ID+".yaml"),
		strings.Replace(commandtest.Config(server.URL, "test-external"), "}\nusers:", ", certificate-authority-data: "+ca+"}\nusers:", 1))
	if err := os.Mkdir(filepath.Join(other, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "child"), filepath.Join(env.Store.Root, "jump")); err != nil {
		t.Fatal(err)
	}
	// filepath.Join 会消去这里要测试的软链接加 .. 路径。
	t.Setenv("KUBECONFIG", env.Store.Root+"/jump/../configs/"+before[0].ID+".yaml")
	out := invoke(t, "", "current")
	if !strings.Contains(out, server.URL) || !strings.Contains(out, "Outside the library") {
		t.Fatalf("external configuration reported as managed:\n%s", out)
	}
	invoke(t, "", "probe")
	after := commandtest.Entries(t, env.Store)
	if len(after) != 1 || after[0].Probe != before[0].Probe {
		t.Fatal("external probe altered managed history")
	}
}

func TestGlobalAndLibraryLocksDoNotCollide(t *testing.T) {
	env := commandtest.Isolate(t)
	t.Setenv("KUBENAV_HOME", filepath.Join(env.Home, ".kswitch-default"))
	source := filepath.Join(env.Home, "source")
	clitest.Put(t, source, commandtest.Config("https://guards.example.invalid", "test-only"))
	invoke(t, "y\n", "import", "--no-edit", source)
	done := make(chan int, 1)
	go func() {
		_, code := execute("", "use", "source")
		done <- code
	}()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("use exit %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("switch blocked on its own global lock")
	}
	invoke(t, "", "current")
}
