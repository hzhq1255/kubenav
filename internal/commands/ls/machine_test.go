package ls

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

type countedLibrary struct {
	populatedLibrary
	queries, defaults, paths int
}

func (d *countedLibrary) Catalog() ([]environment.Item, error) {
	d.queries++
	return d.populatedLibrary.Catalog()
}

func (d *countedLibrary) DefaultID() string { d.defaults++; return "default" }

func (d *countedLibrary) ConfigPath(string) string {
	if d.defaults != 1 {
		panic("投影前应先取得默认 ID")
	}
	d.paths++
	return "/managed/demo"
}

type machineOnly struct{ io.Writer }

func (machineOnly) TerminalWidth() int { panic("机器输出不应构造人读界面") }

func TestListPrinterReceivesOnlySelectedModel(t *testing.T) {
	for _, format := range []string{"table", "json", "yaml", "go-template"} {
		t.Run(format, func(t *testing.T) {
			d := &countedLibrary{}
			var out io.Writer = machineOnly{io.Discard}
			if format == "table" {
				out = io.Discard
			}
			calls := 0
			o := output.New(out, nil, locale.English).WithMachinePrinter(func(_ io.Writer, value any, _ protocol.Format) error {
				calls++
				rows, ok := value.([]protocol.Entry)
				if !ok || len(rows) != 1 || rows[0].Name != "demo" || rows[0].ConfigPath != "/managed/demo" || d.paths != 1 {
					t.Fatal("Printer 只应收到准备好的公开条目")
				}
				return nil
			})
			cmd := New(Options{Directory: d, Defaults: d, Output: o})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"-o", format})
			err := cmd.Execute()
			wantQueries, wantPrints := 1, 1
			if format == "table" {
				wantPrints = 0
			}
			if format == "go-template" {
				wantQueries, wantPrints = 0, 0
			}
			if (err != nil) != (wantQueries == 0) || d.queries != wantQueries || d.defaults != wantQueries || d.paths != wantPrints || calls != wantPrints {
				t.Fatalf("err=%v queries=%d defaults=%d paths=%d prints=%d", err, d.queries, d.defaults, d.paths, calls)
			}
		})
	}
}

func TestListMachineOutputEmptyAndInvalid(t *testing.T) {
	list := func(args ...string) (string, error) {
		var out bytes.Buffer
		cmd := New(Options{Directory: emptyLibrary{}, Defaults: emptyLibrary{}, Output: output.New(&out, nil, locale.English)})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs(append([]string{}, args...))
		err := cmd.Execute()
		return out.String(), err
	}
	if out, err := list("-o", "json"); err != nil || out != "[]\n" {
		t.Fatalf("empty library should be an empty JSON array, got %q", out)
	}
	if out, err := list("-o", "yaml"); err != nil || out != "[]\n" {
		t.Fatalf("empty library should be an empty YAML sequence, got %q", out)
	}
	if out, err := list("-o", "xml"); err == nil || !strings.Contains(err.Error(), "unsupported output format") {
		t.Fatalf("invalid format: %v\n%s", err, out)
	}
	if out, err := list(); err != nil || !strings.Contains(out, "The library is empty") || strings.Contains(out, `"id"`) {
		t.Fatalf("table output should keep the human empty state:\n%s", out)
	}
}
