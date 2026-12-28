package edit

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

type readOnlyDirectory struct{}

func (readOnlyDirectory) Entries() ([]model.Entry, error) { return nil, nil }
func (readOnlyDirectory) Edit(model.Entry, model.Metadata) error {
	panic("预览失败后不应写入")
}

type conflictingDirectory struct {
	readErr error
	writes  int
}

func (d *conflictingDirectory) Entries() ([]model.Entry, error) { return nil, d.readErr }
func (d *conflictingDirectory) Edit(model.Entry, model.Metadata) error {
	d.writes++
	return environment.ErrMetadataChanged
}

func TestEditFailuresDoNotReportSuccess(t *testing.T) {
	readErr := errors.New("read failed")
	for _, tc := range []struct {
		name                       string
		read, form, confirm        error
		want                       error
		previews, confirms, writes int
	}{
		{"read", readErr, nil, nil, readErr, 0, 0, 0},
		{"cancel-form", nil, interaction.ErrCancelled, nil, interaction.ErrCancelled, 0, 0, 0},
		{"cancel-confirm", nil, nil, interaction.ErrCancelled, interaction.ErrCancelled, 1, 1, 0},
		{"conflict", nil, nil, nil, environment.ErrMetadataChanged, 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := &conflictingDirectory{readErr: tc.read}
			previews, confirms := 0, 0
			cmd := New(Options{
				Directory: dir,
				Choose: func(string, string) (environment.Item, error) {
					return environment.Item{Entry: model.Entry{ID: "selected", Name: "old"}}, nil
				},
				Form: func(_ string, m *model.Metadata, _ interaction.Suggestions) error {
					m.Name = "new"
					return tc.form
				},
				Preview: func(model.Entry, model.Metadata, bool) error { previews++; return nil },
				Confirm: func(string) error { confirms++; return tc.confirm },
				Saved:   func(string, bool) { t.Fatal("编辑失败后不应报告成功") },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"old"})
			if err := cmd.Execute(); err != tc.want || previews != tc.previews || confirms != tc.confirms || dir.writes != tc.writes {
				t.Fatalf("err=%v previews=%d confirms=%d writes=%d", err, previews, confirms, dir.writes)
			}
		})
	}
}

func TestEditStopsAtPreviewFailure(t *testing.T) {
	failure := errors.New("preview failed")
	cmd := New(Options{
		Directory: readOnlyDirectory{},
		Choose: func(query, title string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected", Name: "old"}}, nil
		},
		Form: func(_ string, metadata *model.Metadata, _ interaction.Suggestions) error {
			metadata.Name = "new"
			return nil
		},
		Preview: func(original model.Entry, edited model.Metadata, changed bool) error {
			if !changed || original.ID != "selected" || original.Name != "old" || edited.Name != "new" {
				t.Fatal("预览缺少选中条目的原始信息或编辑结果")
			}
			return failure
		},
		Confirm: func(string) error { t.Fatal("预览失败后不应确认"); return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"old"})
	if err := cmd.Execute(); err != failure {
		t.Fatalf("预览错误变为 %v", err)
	}
}
