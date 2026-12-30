package importcmd

import (
	"bufio"
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/importing"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestSourceMenuRoutesOnlyLocalPathToEditor(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  importing.ImportSource
	}{
		{"1\n", importing.ImportSource{Kind: importing.LocalFile, Locator: "团队 A"}},
		{"legacy\n", importing.ImportSource{Kind: importing.LegacyFiles}},
		{"ssh\nalias\nremote\n", importing.ImportSource{Kind: importing.SSHHost, Locator: "alias", Path: "remote"}},
	} {
		var out bytes.Buffer
		in := bufio.NewReader(strings.NewReader(tc.input + "ny\n"))
		edited := false
		m := Menu{Console: console.Console{In: in, Out: &out, Lang: locale.English}, AskLocalPath: func(string) (string, error) {
			edited = true
			return "团队 A", nil
		}}
		got, err := m.Source()
		if err != nil || got != tc.want || edited != (tc.want.Kind == importing.LocalFile) || !strings.Contains(out.String(), "Import source") {
			t.Fatalf("input=%q source=%+v edited=%v err=%v output=%q", tc.input, got, edited, err, out.String())
		}
		if line, err := in.ReadString('\n'); err != nil || line != "ny\n" {
			t.Fatalf("后续确认被提前读取：%q %v", line, err)
		}
	}
}

func TestSourceMenuStopsBeforePathInput(t *testing.T) {
	for _, input := range []string{"", "q\n", "\n", "unknown\n"} {
		m := Menu{Console: console.Console{In: bufio.NewReader(strings.NewReader(input)), Out: &bytes.Buffer{}, Lang: locale.English}}
		_, err := m.Source()
		if input == "unknown\n" {
			if err == nil || err.Error() != "unknown source" {
				t.Fatalf("input=%q err=%v", input, err)
			}
		} else if !errors.Is(err, interaction.ErrCancelled) {
			t.Fatalf("input=%q err=%v", input, err)
		}
	}
}

func TestContextMenuPreservesOrderAndCurrent(t *testing.T) {
	_, invalid := kube.Parse([]byte("token: synthetic-private"))
	rows := []importing.SourceContext{{Name: "西区"}, {Name: "east", Current: true}, {Name: "invalid", Problem: invalid}}
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{"", []string{"east"}},
		{"2, 1,2", []string{"east", "西区"}},
		{"all", []string{"西区", "east", "invalid"}},
	} {
		var out bytes.Buffer
		m := Menu{Console: console.Console{In: bufio.NewReader(strings.NewReader(tc.input + "\n")), Out: &out, Lang: locale.English}}
		got, err := m.ChooseContexts("source", rows)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("input=%q got=%q err=%v", tc.input, got, err)
		}
		for _, want := range []string{"2. east *", "Problem: invalid kubeconfig or no contexts (content omitted)", "default 2"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("缺少 %q：%q", want, out.String())
			}
		}
	}
}

func TestContextMenuRejectsIncompleteSelection(t *testing.T) {
	for _, input := range []string{"", "\n", "q\n", "1,4\n"} {
		m := Menu{Console: console.Console{In: bufio.NewReader(strings.NewReader(input)), Out: &bytes.Buffer{}, Lang: locale.English}}
		got, err := m.ChooseContexts("source", []importing.SourceContext{{Name: "west"}})
		if got != nil || err == nil {
			t.Fatalf("input=%q got=%q err=%v", input, got, err)
		}
		if input == "1,4\n" {
			if err.Error() != "invalid context selection" {
				t.Fatal(err)
			}
		} else if !errors.Is(err, interaction.ErrCancelled) {
			t.Fatal(err)
		}
	}
}
