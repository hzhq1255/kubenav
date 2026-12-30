package path

import (
	"io"
	"os"
	"path/filepath"

	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/environment"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/spf13/cobra"
)

type Lookup interface {
	LookupEntries() ([]model.Entry, error)
}

type Options struct {
	Lookup    Lookup
	Directory interface{ ConfigPath(string) string }
	Out       io.Writer
}

// WriteEffective 处理无参数请求，必须先于语言偏好和配置库初始化。
func WriteEffective(out io.Writer) error {
	value := os.Getenv("KUBECONFIG")
	if value == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		value, err = filepath.Abs(filepath.Join(home, ".kube", "config"))
		if err != nil {
			return err
		}
	}
	return output.Raw(out, value+"\n")
}

func New(o Options) *cobra.Command {
	return cli.ExactCommand("path [NAME|ID]", "Print the effective or managed config path", func(args []string) error {
		if len(args) != 1 {
			return cli.ErrSyntax
		}
		entries, err := o.Lookup.LookupEntries()
		if err != nil {
			return err
		}
		id, err := environment.ExactID(entries, args[0])
		if err != nil {
			return err
		}
		return output.Raw(o.Out, o.Directory.ConfigPath(id)+"\n")
	})
}
