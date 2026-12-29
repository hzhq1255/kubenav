// Package integration_test 通过正式命令入口验证跨命令工作流。
package integration_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/commands"
)

func invoke(t *testing.T, input string, args ...string) string {
	t.Helper()
	var output bytes.Buffer
	if code := commands.Execute(args, strings.NewReader(input), &output, &output); code != 0 {
		t.Fatalf("%v: exit %d\n%s", args, code, output.String())
	}
	return output.String()
}

func requireFailure(t *testing.T, input string, args ...string) {
	t.Helper()
	var output bytes.Buffer
	if code := commands.Execute(args, strings.NewReader(input), &output, &output); code != 1 {
		t.Fatalf("%v: expected exit 1, got %d\n%s", args, code, output.String())
	}
}
