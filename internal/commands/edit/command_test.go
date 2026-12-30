package edit

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/locale"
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
			var preview, result bytes.Buffer
			confirms := 0
			cmd := New(Options{
				Directory: dir,
				Choose: func(string, string) (environment.Item, error) {
					return environment.Item{Entry: model.Entry{ID: "selected", Name: "old"}}, nil
				},
				Form: func(_ string, m *model.Metadata, _ interaction.Suggestions) error {
					m.Name = "new"
					return tc.form
				},
				Output:  output.New(&result, &preview, locale.English),
				Confirm: func(string) error { confirms++; return tc.confirm },
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"old"})
			err := cmd.Execute()
			previews := strings.Count(preview.String(), "Edit preview\n")
			if err != tc.want || previews != tc.previews || confirms != tc.confirms || dir.writes != tc.writes || result.Len() != 0 {
				t.Fatalf("err=%v previews=%d confirms=%d writes=%d", err, previews, confirms, dir.writes)
			}
		})
	}
}

type failingPreview struct{ text bytes.Buffer }

func (w *failingPreview) Write(p []byte) (int, error) {
	n, err := w.text.Write(p)
	if bytes.Contains(p, []byte("Name (after)")) {
		return n, errors.New("private write error")
	}
	return n, err
}

func TestEditStopsAtPreviewFailure(t *testing.T) {
	var preview failingPreview
	cmd := New(Options{
		Directory: readOnlyDirectory{},
		Choose: func(query, title string) (environment.Item, error) {
			return environment.Item{Entry: model.Entry{ID: "selected", Name: "old"}}, nil
		},
		Form: func(_ string, metadata *model.Metadata, _ interaction.Suggestions) error {
			metadata.Name = "new"
			return nil
		},
		Output:  output.New(nil, &preview, locale.English),
		Confirm: func(string) error { t.Fatal("预览失败后不应确认"); return nil },
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"old"})
	if err := cmd.Execute(); err == nil || err.Error() != "cannot display complete preview" {
		t.Fatalf("预览错误变为 %v", err)
	}
	if got := preview.text.String(); got != "Edit preview\n  Name: old\n  ID: selected\n  Name (before): old\n  Name (after): new\n" {
		t.Fatalf("预览缺少选中条目的原始信息或编辑结果：%q", got)
	}
}
