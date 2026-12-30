package restore

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type previewOutput struct {
	buf   bytes.Buffer
	short bool
}

func (w *previewOutput) Write(p []byte) (int, error) {
	if w.short && strings.Contains(string(p), "Probe results") {
		return w.buf.Write(p[:len(p)-1])
	}
	return w.buf.Write(p)
}

func TestRestoreStopsBeforeSuccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
	}{
		{"preview", nil},
		{"cancel", interaction.ErrCancelled},
		{"publish", errors.New("target changed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reported bytes.Buffer
			preview := previewOutput{short: tc.name == "preview"}
			confirmed := false
			failure := tc.failure
			cmd := New(Options{
				Restorer: restoreFunc(func(path, root string, confirm func(backup.RestorePreview) error) (string, error) {
					if path != "source" || root != "new library" {
						t.Fatalf("path=%q root=%q", path, root)
					}
					if err := confirm(backup.RestorePreview{Target: root}); err != nil {
						if tc.name == "preview" {
							if err.Error() != "cannot display complete preview" {
								t.Fatal(err)
							}
							failure = err
						}
						return "", err
					}
					if tc.name != "publish" {
						t.Fatal("预览失败或取消后仍尝试发布")
					}
					return root, tc.failure
				}),
				Output: output.New(&reported, &preview, locale.English),
				Confirm: func(string) error {
					confirmed = true
					if tc.name == "cancel" {
						return tc.failure
					}
					return nil
				},
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"source", "--to", "new library"})
			err := cmd.Execute()
			previewed := strings.Contains(preview.buf.String(), "Target library: new library\n")
			if err == nil || err != failure || !previewed || confirmed != (tc.name != "preview") || reported.Len() != 0 {
				t.Fatalf("err=%v previewed=%v confirmed=%v", err, previewed, confirmed)
			}
		})
	}
}
