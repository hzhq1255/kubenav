package restore

import (
	"bytes"
	"testing"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
)

type restoreFunc func(string, string, func(backup.RestorePreview) error) (string, error)

func (f restoreFunc) Restore(path, root string, confirm func(backup.RestorePreview) error) (string, error) {
	return f(path, root, confirm)
}

func TestRestoreReportsPublishedTargetOnce(t *testing.T) {
	const target = "/resolved/new library"
	var reported, preview bytes.Buffer
	cmd := New(Options{
		Restorer: restoreFunc(func(path, root string, confirm func(backup.RestorePreview) error) (string, error) {
			if path != "source" || root != "./new library" {
				t.Fatalf("path=%q root=%q", path, root)
			}
			if err := confirm(backup.RestorePreview{Target: target, Count: 3, Dependencies: map[string]int{"z": 2, "a": 1}}); err != nil {
				return "", err
			}
			return target, nil
		}),
		Output: output.New(&reported, &preview, locale.English),
		Confirm: func(prompt string) error {
			want := "Restore preview\n  Target library: " + target + "\n  Entries: 3\n  a: 1\n  z: 2\nProbe results are historical. Global default and KUBECONFIG will not change.\n"
			if prompt != "Restore to this empty library?" || preview.String() != want || reported.Len() != 0 {
				t.Fatalf("确认前 prompt=%q preview=%q reported=%q", prompt, preview.String(), reported.String())
			}
			return nil
		},
	})
	cmd.SetArgs([]string{"--to", "./new library", "source"})
	if err := cmd.Execute(); err != nil || reported.String() != "Restored library: "+target+"\n" {
		t.Fatalf("err=%v reported=%q", err, reported.String())
	}
}
