package view

import (
	"bytes"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/presentation"
)

func TestRoleStyleBytes(t *testing.T) {
	u := UI{ANSI: true}
	for role, want := range map[presentation.Role]string{
		presentation.Plain:      "x",
		presentation.Heading:    "\x1b[1mx\x1b[0m",
		presentation.Focus:      "\x1b[36mx\x1b[0m",
		presentation.Success:    "\x1b[32mx\x1b[0m",
		presentation.Warning:    "\x1b[33mx\x1b[0m",
		presentation.Failure:    "\x1b[31mx\x1b[0m",
		presentation.Decoration: "\x1b[2mx\x1b[0m",
	} {
		if got := u.Paint("x", role); got != want {
			t.Errorf("role=%v got=%q want=%q", role, got, want)
		}
	}
}

func TestEmptyFieldsAndGroupsDoNotAddLines(t *testing.T) {
	var out bytes.Buffer
	u := New(&out, locale.English)
	u.Fields("  ")
	u.Detail("Entry", []interaction.DetailField{interaction.Field("Name", "demo")}, nil, nil)
	if got := out.String(); got != "Entry\n  Name: demo\n" {
		t.Fatalf("空字段或分组改变了详情布局：%q", got)
	}
}
