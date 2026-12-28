package ls

import (
	"bytes"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment"
)

type emptyLibrary struct{}

func (emptyLibrary) Catalog() ([]environment.Item, error) { return nil, nil }
func (emptyLibrary) ConfigPath(string) string             { panic("空目录不应查询路径") }
func (emptyLibrary) DefaultID() string                    { return "" }

func TestListEmptyMachineSkipsHumanOutput(t *testing.T) {
	var out bytes.Buffer
	cmd := New(Options{Directory: emptyLibrary{}, Defaults: emptyLibrary{}, Out: &out})
	cmd.SetArgs([]string{"search", "--tag", "a,b", "--tag", "c", "-o", " JSON "})
	if err := cmd.Execute(); err != nil || out.String() != "[]\n" {
		t.Fatalf("空目录机器输出 %q: %v", out.String(), err)
	}
}
