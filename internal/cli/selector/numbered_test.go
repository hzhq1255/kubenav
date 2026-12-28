package selector

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli/console"
	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/interaction"
)

func TestNumberedEntryRetriesOnlyOnTerminal(t *testing.T) {
	rows := []environment.Item{
		{Entry: model.Entry{ID: "alpha-id", Name: "same", Group: "east"}},
		{Entry: model.Entry{ID: "beta-id", Name: "same", Tags: []string{"west"}}, ViewedDigest: "snapshot", Server: "https://api.invalid/private"},
	}
	for _, terminal := range []bool{true, false} {
		var out bytes.Buffer
		in := bufio.NewReader(strings.NewReader("/WEST\n1\n2\nnext\n"))
		c := console.Console{In: in, Out: &out, Lang: locale.English}
		got, err := ChooseNumbered(c, terminal, func() string { return "beta-id" }, rows, "same", "Choose a context")
		if strings.Contains(out.String(), "/private") || !strings.Contains(out.String(), "2. * same") {
			t.Fatalf("菜单标记或脱敏异常：%q", out.String())
		}
		next, _ := in.ReadString('\n')
		if terminal {
			if err != nil || got.ID != "beta-id" || got.ViewedDigest != "snapshot" || next != "next\n" || !strings.Contains(out.String(), "Invalid selection.") {
				t.Fatalf("交互重试：%q %v %q %q", got.ID, err, next, out.String())
			}
		} else if err == nil || err.Error() != "invalid selection" || next != "2\n" {
			t.Fatalf("重定向输入不应重试：%v %q", err, next)
		}
	}
}

func TestNumberedEntryHidesConfigErrorAndCancelsOnEOF(t *testing.T) {
	rows := []environment.Item{{
		Entry:         model.Entry{ID: "broken-id", Name: "broken"},
		ConfigProblem: errors.New("private detail"),
	}}
	var out bytes.Buffer
	c := console.Console{In: bufio.NewReader(strings.NewReader("")), Out: &out, Lang: locale.English}
	got, err := ChooseNumbered(c, false, func() string { return "" }, rows, "", "Choose a context")
	if !errors.Is(err, interaction.ErrCancelled) || got.ID != "" {
		t.Fatalf("EOF 时不应选中条目：%q %v", got.ID, err)
	}
	if !strings.Contains(out.String(), "Status: invalid config") || strings.Contains(out.String(), "private detail") {
		t.Fatalf("无效配置应只显示固定提示：%q", out.String())
	}
}

func TestNumberedNamespaceReturnsOriginalName(t *testing.T) {
	candidates := activation.NamespaceCandidates{Names: []string{"team", "default"}, Online: true}
	for _, input := range []string{"1\n", "q\n", "", "0\n"} {
		var out bytes.Buffer
		c := console.Console{In: bufio.NewReader(strings.NewReader(input)), Out: &out, Lang: locale.English}
		got, err := ChooseNumberedNamespace(c, candidates)
		if !strings.Contains(out.String(), "2. * default") || !strings.Contains(out.String(), "Candidates from the API Server.") {
			t.Fatalf("缺少默认标记或来源：%q", out.String())
		}
		switch input {
		case "1\n":
			if err != nil || got != "team" {
				t.Fatalf("got=%q err=%v", got, err)
			}
		case "0\n":
			if got != "" || err == nil || err.Error() != "invalid selection" {
				t.Fatalf("got=%q err=%v", got, err)
			}
		default:
			if got != "" || !errors.Is(err, interaction.ErrCancelled) {
				t.Fatalf("got=%q err=%v", got, err)
			}
		}
	}
}
