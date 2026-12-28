package restore

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/backup"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type restoreFunc func(string, string, func(backup.RestorePreview) error) (string, error)

func (f restoreFunc) Restore(path, root string, confirm func(backup.RestorePreview) error) (string, error) {
	return f(path, root, confirm)
}

func TestRestoreReportsPublishedTargetOnce(t *testing.T) {
	const target = "/resolved/new library"
	var reported []string
	cmd := New(Options{
		Restorer: restoreFunc(func(path, root string, confirm func(backup.RestorePreview) error) (string, error) {
			if path != "source" || root != "./new library" {
				t.Fatalf("path=%q root=%q", path, root)
			}
			if err := confirm(backup.RestorePreview{Target: target}); err != nil {
				return "", err
			}
			return target, nil
		}),
		Preview: func(p backup.RestorePreview) error {
			if p.Target != target {
				t.Fatalf("预览目标 %q", p.Target)
			}
			return nil
		},
		Confirm:  func(string) error { return nil },
		Restored: func(path string) { reported = append(reported, path) },
	})
	cmd.SetArgs([]string{"--to", "./new library", "source"})
	if err := cmd.Execute(); err != nil || len(reported) != 1 || reported[0] != target {
		t.Fatalf("err=%v reported=%q", err, reported)
	}
}

func TestRestoreStopsBeforeSuccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
	}{
		{"preview", errors.New("incomplete preview")},
		{"cancel", interaction.ErrCancelled},
		{"publish", errors.New("target changed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previewed, confirmed := false, false
			cmd := New(Options{
				Restorer: restoreFunc(func(path, root string, confirm func(backup.RestorePreview) error) (string, error) {
					if path != "source" || root != "new library" {
						t.Fatalf("path=%q root=%q", path, root)
					}
					if err := confirm(backup.RestorePreview{Target: root}); err != nil {
						return "", err
					}
					if tc.name != "publish" {
						t.Fatal("预览失败或取消后仍尝试发布")
					}
					return root, tc.failure
				}),
				Preview: func(p backup.RestorePreview) error {
					previewed = p.Target == "new library"
					if tc.name == "preview" {
						return tc.failure
					}
					return nil
				},
				Confirm: func(string) error {
					confirmed = true
					if tc.name == "cancel" {
						return tc.failure
					}
					return nil
				},
				Restored: func(string) { t.Fatal("失败后不应报告恢复成功") },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"source", "--to", "new library"})
			if err := cmd.Execute(); err != tc.failure || !previewed || confirmed != (tc.name != "preview") {
				t.Fatalf("err=%v previewed=%v confirmed=%v", err, previewed, confirmed)
			}
		})
	}
}
