package backup

import (
	"errors"
	"testing"

	"github.com/hzhq1255/kubenav/internal/cli"
)

func TestBackupRejectsInvalidArityBeforeExport(t *testing.T) {
	for _, args := range [][]string{{}, {"first", "second"}} {
		cmd := New(Options{Exporter: exportFunc(func(string) (string, error) {
			t.Fatal("参数无效时不应创建归档")
			return "", nil
		})})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		cmd.SetArgs(args)
		if err := cmd.Execute(); !errors.Is(err, cli.ErrSyntax) {
			t.Fatalf("backup %q: %v", args, err)
		}
	}
}
