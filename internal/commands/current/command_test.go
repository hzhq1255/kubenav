package current

import (
	"bytes"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/kube"
)

func TestDisabledFieldDoesNotFallBackToDetails(t *testing.T) {
	for _, flag := range []string{"--prompt=false", "--get-context=false"} {
		cmd := New(Options{})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{flag})
		if err := cmd.Execute(); err != cli.ErrSyntax {
			t.Fatalf("%s: %v", flag, err)
		}
	}
}

type effectiveOnly struct{ env string }

func (r *effectiveOnly) Effective(env string) (activation.Current, error) {
	r.env = env
	return activation.Current{Details: kube.Details{Context: "demo"}}, nil
}

func (*effectiveOnly) Current(string) (activation.Current, error) {
	panic("提示符与单字段查询不应加载目录详情")
}

func TestShellFieldsUseEffectiveOnly(t *testing.T) {
	t.Setenv("KUBECONFIG", "first:second")
	for _, tc := range []struct{ flag, want string }{
		{"--prompt", "demo\ndemo\n\n"},
		{"--get-namespace", "default\n"},
		{"--get-config-name", "demo\n"},
	} {
		var out bytes.Buffer
		reader := &effectiveOnly{}
		cmd := New(Options{Reader: reader, Out: &out})
		cmd.SetArgs([]string{tc.flag})
		if err := cmd.Execute(); err != nil || reader.env != "first:second" || out.String() != tc.want {
			t.Fatalf("%s: env=%q output=%q err=%v", tc.flag, reader.env, out.String(), err)
		}
	}
}
