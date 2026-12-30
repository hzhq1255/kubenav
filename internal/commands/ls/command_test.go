package ls

import (
	"bytes"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
)

type emptyLibrary struct{}

func (emptyLibrary) Catalog() ([]environment.Item, error) { return nil, nil }
func (emptyLibrary) ConfigPath(string) string             { panic("空目录不应查询路径") }
func (emptyLibrary) DefaultID() string                    { return "" }

type populatedLibrary struct{ emptyLibrary }

func (populatedLibrary) Catalog() ([]environment.Item, error) {
	return []environment.Item{{Entry: model.Entry{Name: "demo"}}}, nil
}

func TestListRendersEmptyAndFilteredHints(t *testing.T) {
	for _, tc := range []struct {
		empty bool
		want  string
	}{
		{true, "The library is empty. Add an entry with kubenav import.\n"},
		{false, "No matching contexts. Change the query or filters.\n"},
	} {
		var out bytes.Buffer
		o := Options{Directory: populatedLibrary{}, Defaults: emptyLibrary{}, Output: output.New(&out, nil, locale.English)}
		if tc.empty {
			o.Directory = emptyLibrary{}
		}
		cmd := New(o)
		cmd.SetArgs([]string{"absent"})
		if err := cmd.Execute(); err != nil || out.String() != tc.want {
			t.Fatalf("empty=%v output=%q err=%v", tc.empty, out.String(), err)
		}
	}
}

func TestListEmptyMachineSkipsHumanOutput(t *testing.T) {
	var out bytes.Buffer
	cmd := New(Options{Directory: emptyLibrary{}, Defaults: emptyLibrary{}, Output: output.New(&out, nil, locale.English)})
	cmd.SetArgs([]string{"search", "--tag", "a,b", "--tag", "c", "-o", " JSON "})
	if err := cmd.Execute(); err != nil || out.String() != "[]\n" {
		t.Fatalf("空目录机器输出 %q: %v", out.String(), err)
	}
}
