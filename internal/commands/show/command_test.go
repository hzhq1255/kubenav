package show

import (
	"errors"
	"testing"
)

func TestMachineShowStopsAtExactLookup(t *testing.T) {
	ambiguous := errors.New("ambiguous")
	cmd := New(Options{Exact: func(query string) (string, error) {
		if query != "two words" {
			t.Fatalf("目标被改写: %q", query)
		}
		return "", ambiguous
	}})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"two words", "--output", "yaml"})
	if err := cmd.Execute(); err != ambiguous {
		t.Fatalf("未保留精确查找错误: %v", err)
	}
}
