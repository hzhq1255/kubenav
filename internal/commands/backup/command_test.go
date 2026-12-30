package backup

import (
	"bytes"
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

type exportFunc func(string) (string, error)

func (f exportFunc) Backup(path string) (string, error) { return f(path) }

func TestBackupReportsOnlySavedPath(t *testing.T) {
	for _, failure := range []error{nil, errors.New("archive failed")} {
		var result bytes.Buffer
		cmd := New(Options{
			Exporter: exportFunc(func(path string) (string, error) {
				if path != "relative file" {
					t.Fatalf("路径被改写: %q", path)
				}
				return "/saved/file", failure
			}),
			Output: output.New(&result, nil, locale.English),
		})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{"relative file"})
		want := "Private backup saved (unencrypted credentials): /saved/file\n"
		if failure != nil {
			want = ""
		}
		if err := cmd.Execute(); err != failure || result.String() != want {
			t.Fatalf("err=%v result=%q", err, result.String())
		}
	}
}
