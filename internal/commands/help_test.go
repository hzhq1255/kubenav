package commands

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
)

func TestOfflineMetadata(t *testing.T) {
	for _, tc := range []struct {
		args string
		want string
	}{
		{"commands", "backup\ncurrent\nedit\nimport\nls\nns\npath\nprobe\nrepair\nrestore\nrm\nrun\nshell\nshow\ntui\nuse\n"},
		{"flags ls", "--context\n--group\n--namespace\n-o\n--output\n--schema\n--status\n--tag\n"},
		{"flags unknown", ""},
	} {
		var out bytes.Buffer
		if !writeMetadata(&out, strings.Fields("__command_metadata "+tc.args)) || out.String() != tc.want {
			t.Errorf("%s: %q", tc.args, out.String())
		}
	}
	for _, args := range []string{"", "ls", "other commands", "__command_metadata", "__command_metadata flags", "__command_metadata commands ls", "__command_metadata flags ls extra", "__command_metadata unknown ls"} {
		var out bytes.Buffer
		if writeMetadata(&out, strings.Fields(args)) || out.Len() != 0 {
			t.Errorf("不应截获 %q: %q", args, out.String())
		}
	}
}

func TestRootHelpIncludesEveryCommandOnce(t *testing.T) {
	for _, lang := range []locale.Language{locale.English, locale.SimplifiedChinese} {
		root := newRoot(rootOptions{})
		var out bytes.Buffer
		writeRootHelp(&out, lang, root)
		_, groups, ok := strings.Cut(out.String(), lang.Text("Switch and inspect"))
		if !ok {
			t.Fatal("缺少命令分组")
		}
		for _, cmd := range root.Commands() {
			if strings.Count(groups, "kubenav "+cmd.Use) != 1 {
				t.Errorf("帮助中命令缺失或重复：%q", cmd.Use)
			}
		}
	}
}
