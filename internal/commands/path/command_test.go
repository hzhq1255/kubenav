package path

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment/model"
)

func TestEffectivePathUsesHomeWithoutOverride(t *testing.T) {
	t.Setenv("KUBECONFIG", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out bytes.Buffer
	if err := WriteEffective(&out); err != nil || out.String() != filepath.Join(home, ".kube", "config")+"\n" {
		t.Fatalf("默认入口 %q: %v", out.String(), err)
	}
	t.Setenv("HOME", "")
	out.Reset()
	if err := WriteEffective(&out); err == nil || out.Len() != 0 {
		t.Fatalf("缺少 HOME 时输出 %q: %v", out.String(), err)
	}
}

func TestEffectivePathBypassesHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("KUBECONFIG", "one :./two:three ")
	var out bytes.Buffer
	if err := WriteEffective(&out); err != nil || out.String() != "one :./two:three \n" {
		t.Fatalf("output=%q err=%v", out.String(), err)
	}
}

type failedLookup struct{ err error }

func (f failedLookup) LookupEntries() ([]model.Entry, error) { return nil, f.err }

func TestPathStopsOnLookupFailure(t *testing.T) {
	var out bytes.Buffer
	failure := errors.New("lookup failed")
	cmd := New(Options{Lookup: failedLookup{failure}, Out: &out})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs([]string{"demo"})
	if err := cmd.Execute(); err != failure || out.Len() != 0 {
		t.Fatalf("output=%q err=%v", out.String(), err)
	}
}
