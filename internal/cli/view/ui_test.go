package view

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func TestSectionHeadingAndStyledSpaces(t *testing.T) {
	data := Details{Title: "demo", Sections: []string{"Configuration sources"}, Groups: [][]interaction.DetailField{{interaction.Field("Context", "blue  ")}}}
	for _, width := range []int{20, 24, 60, 80, 120} {
		var plain, styled bytes.Buffer
		u := UI{Out: &plain, Lang: i18n.English, Sized: true, Width: width}
		PrintDetails(u, data)
		u.Out, u.ANSI = &styled, true
		PrintDetails(u, data)
		clean := strings.NewReplacer("\x1b[95m", "", "\x1b[94m", "").Replace(stripStyle(styled.String()))
		if clean != plain.String() || !strings.Contains(strings.ReplaceAll(clean, "\n", " "), "Configuration sources") {
			t.Errorf("%d: %q / %q", width, clean, plain.String())
		}
	}
}

func TestRoleStyleBytes(t *testing.T) {
	u := UI{ANSI: true}
	for role, want := range map[presentation.Role]string{
		presentation.Plain:      "x",
		presentation.Heading:    "\x1b[1mx\x1b[0m",
		presentation.Focus:      "\x1b[96mx\x1b[0m",
		presentation.Success:    "\x1b[92mx\x1b[0m",
		presentation.Warning:    "\x1b[93mx\x1b[0m",
		presentation.Failure:    "\x1b[91mx\x1b[0m",
		presentation.Decoration: "\x1b[2mx\x1b[0m",
	} {
		if got := u.Paint("x", role); got != want {
			t.Errorf("role=%v got=%q want=%q", role, got, want)
		}
	}
}

func TestEmptyFieldsAndGroupsDoNotAddLines(t *testing.T) {
	var out bytes.Buffer
	u := New(&out, i18n.English)
	u.Fields("  ")
	u.Detail("Entry", []interaction.DetailField{interaction.Field("Name", "demo")}, nil, nil)
	if got := out.String(); got != "Entry\n  Name: demo\n" {
		t.Fatalf("空字段或分组改变了详情布局：%q", got)
	}
}
