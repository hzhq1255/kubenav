package commands

import (
	"slices"
	"testing"
)

func TestRootSchemaRegistration(t *testing.T) {
	root := newRoot(rootOptions{})
	var names []string
	for _, cmd := range root.Commands() {
		if flag := cmd.Flags().Lookup("schema"); flag != nil {
			if flag.Hidden || flag.DefValue != "false" || flag.Changed {
				t.Errorf("%s 的 --schema 应可见且默认关闭", cmd.Name())
			}
			names = append(names, cmd.Name())
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"current", "ls", "probe", "show"}) {
		t.Fatalf("注册了 --schema 的命令：%v", names)
	}
}
