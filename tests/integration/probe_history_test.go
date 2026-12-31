package integration_test

import (
	"bytes"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

func TestProbePersistsManagedResultsAndListStaysOffline(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	env := commandtest.Isolate(t)
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/version" {
			fmt.Fprint(w, `{"gitVersion":"v1.35.0"}`)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer test-rejected":
			w.WriteHeader(http.StatusUnauthorized)
			return
		case "Bearer test-allowed":
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(201)
		fmt.Fprint(w, `{"kind":"SelfSubjectReview","status":{"userInfo":{"username":"test-user"}}}`)
	}))
	defer server.Close()
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	withTLS := func(token string) string {
		return strings.Replace(commandtest.Config(server.URL, token), "}\nusers:", ", certificate-authority-data: "+ca+"}\nusers:", 1)
	}
	for _, name := range []string{"rejected", "allowed"} {
		path := filepath.Join(env.Home, name)
		clitest.Put(t, path, withTLS("test-"+name))
		invoke(t, "y\n", "import", "--no-edit", path)
		if name == "rejected" {
			out, code := execute("", "probe", "--all")
			if code != 1 || !strings.HasSuffix(out, "kubenav: probe failed: authentication failed\n") || !strings.Contains(out, kube.Available) {
				t.Fatalf("single-target probe --all: %v\n%s", code, out)
			}
		}
	}
	requests.Store(0)
	var stdout, stderr bytes.Buffer
	code := commands.Execute([]string{"probe", "--all"}, strings.NewReader(""), &stdout, &stderr)
	const unconfirmed = "identity unconfirmed: none of the review endpoints are supported"
	if table := stdout.String(); code != 1 || stderr.String() != "kubenav: one or more checks did not succeed\n" ||
		!strings.HasPrefix(table, "Probe results\n") || strings.Contains(table, "┌") ||
		!strings.Contains(table, kube.Available) || !strings.Contains(table, kube.Authentication) ||
		!strings.Contains(table, unconfirmed) || !strings.Contains(table, "v1:404 → v1beta1:404 → v1alpha1:404") {
		t.Fatalf("probe --all: code=%d stderr=%q\n%s", code, &stderr, table)
	}
	count := requests.Load()
	if count != 6 {
		t.Fatalf("probe did not run both checks and fall back for the unsupported review API: %d", count)
	}
	out := invoke(t, "", "ls", "--status", kube.Available)
	states := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && (fields[0] == "allowed" || fields[0] == "rejected") {
			states[fields[0]] = strings.Join(fields[2:], " ")
		}
	}
	if states["allowed"] != "available" || states["rejected"] != "authentication failed" ||
		strings.Count(out, "Kubernetes version: v1.35.0") != 2 || strings.Count(out, "API Server: "+server.URL) != 2 ||
		strings.Contains(invoke(t, "", "ls", "--status", kube.Authentication), "rejected") || requests.Load() != count {
		t.Fatalf("list failed to show stored results without live requests: %s", out)
	}
	invoke(t, "", "use", "rejected")
	for _, args := range [][]string{{"probe"}, {"probe", "rejected"}} {
		out, code := execute("", args...)
		if code != 1 || !strings.HasSuffix(out, "kubenav: probe failed: authentication failed\n") || !strings.Contains(out, kube.Available) {
			t.Fatalf("%v: %v\n%s", args, code, out)
		}
	}
	invoke(t, "", "use", "allowed")
	invoke(t, "", "probe")
	if out := invoke(t, "", "probe", "allowed"); !strings.Contains(out, kube.Available) || !strings.Contains(out, unconfirmed) {
		t.Fatalf("unsupported review API obscured the available service:\n%s", out)
	}
	outside := filepath.Join(env.Home, "outside")
	clitest.Put(t, outside, withTLS("test-outside"))
	previous := commandtest.Entries(t, env.Store)
	t.Setenv("KUBECONFIG", outside)
	invoke(t, "", "probe")
	next := commandtest.Entries(t, env.Store)
	if len(previous) != len(next) || !slices.EqualFunc(previous, next, func(a, b model.Entry) bool { return a.ID == b.ID && a.Probe == b.Probe }) {
		t.Fatal("probe of a library-external config modified the directory")
	}
}
