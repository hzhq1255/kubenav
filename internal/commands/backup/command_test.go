package backup

import (
	"errors"
	"testing"
)

type exportFunc func(string) (string, error)

func (f exportFunc) Backup(path string) (string, error) { return f(path) }

func TestBackupReportsOnlySavedPath(t *testing.T) {
	for _, failure := range []error{nil, errors.New("archive failed")} {
		var result string
		cmd := New(Options{
			Exporter: exportFunc(func(path string) (string, error) {
				if path != "relative file" {
					t.Fatalf("路径被改写: %q", path)
				}
				return "/saved/file", failure
			}),
			Saved: func(path string) { result = path },
		})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{"relative file"})
		want := "/saved/file"
		if failure != nil {
			want = ""
		}
		if err := cmd.Execute(); err != failure || result != want {
			t.Fatalf("err=%v result=%q", err, result)
		}
	}
}
