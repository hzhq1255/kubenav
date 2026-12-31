package current

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/cli"
	"github.com/hzhq1255/kubenav/internal/cli/output"
	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/protocol"
)

type narrowOutput struct{ bytes.Buffer }

func (*narrowOutput) TerminalWidth() int { return 60 }

type detailReader struct {
	effectiveOnly
	reads int
}

func (r *detailReader) Current(string) (activation.Current, error) {
	r.reads++
	return activation.Current{
		Details:       kube.Details{Context: "demo", Cluster: "cluster"},
		Sources:       []string{"/first  file", "/second"},
		ContextSource: "/second", ClusterSource: "/first  file",
	}, nil
}

func TestCurrentPrinterFailureDoesNotRepeatRead(t *testing.T) {
	r := &detailReader{}
	calls := 0
	o := output.New(io.Discard, nil, i18n.English).WithMachinePrinter(func(_ io.Writer, value any, format protocol.Format) error {
		calls++
		if _, ok := value.(protocol.Current); !ok || format != protocol.JSON {
			t.Fatal("当前配置未按公开投影输出")
		}
		return io.ErrClosedPipe
	})
	cmd := New(Options{Reader: r, Output: o})
	if err := cmd.Flags().Set("output", "json"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.RunE(cmd, nil); !errors.Is(err, io.ErrClosedPipe) || calls != 1 || r.reads != 1 {
		t.Fatalf("读取 %d 次，输出 %d 次，错误 %v", r.reads, calls, err)
	}
}

type wideOutput struct{ bytes.Buffer }

func (*wideOutput) TerminalWidth() int { return 160 }

func TestSessionNamesBeforeSources(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	var out narrowOutput
	cur, _ := (&detailReader{}).Current("")
	cur.Scope = "session"
	cur.Managed = &model.Entry{Name: "prod", ID: "id-prod"}
	cur.Global = &model.Entry{Name: "dev", ID: "id-dev"}
	Options{Output: output.New(&out, nil, i18n.English)}.writeCurrentDetails(cur)
	first := strings.Split(out.String(), "\n")[0]
	if !strings.Contains(first, "prod") || !strings.Contains(first, "Isolated shell") || !strings.Contains(first, "dev") || !strings.Contains(out.String(), "id-dev") {
		t.Fatal(out.String())
	}
}

func TestCurrentSectionOrder(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	cur, _ := (&detailReader{}).Current("")
	var wide wideOutput
	var narrow narrowOutput
	Options{Output: output.New(&wide, nil, i18n.English)}.writeCurrentDetails(cur)
	Options{Output: output.New(&narrow, nil, i18n.English)}.writeCurrentDetails(cur)
	for text, first := range map[string]string{wide.String(): "Active scope", narrow.String(): "Configuration sources"} {
		if !strings.Contains(text, "01  "+first) || !strings.Contains(text, "Kubernetes target  ─") || strings.ContainsRune(text, '\x1b') {
			t.Fatal(text)
		}
	}
}

func TestWideDetailsKeepEachSourceOnce(t *testing.T) {
	t.Setenv("TERM", "xterm")
	var out wideOutput
	a := Options{Output: output.New(&out, nil, i18n.English)}
	cur, _ := (&detailReader{}).Current("")
	a.writeCurrentDetails(cur)
	if strings.Count(out.String(), "/second") != 1 || !strings.Contains(out.String(), "Config source 2") {
		t.Fatal(out.String())
	}
}

func TestNarrowDetailsPreserveSourceOrderAndReferences(t *testing.T) {
	t.Setenv("KUBECONFIG", "/first  file:/second")
	var out narrowOutput
	cmd := New(Options{Reader: &detailReader{}, Output: output.New(&out, nil, i18n.English)})
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, part := range []string{"Config source 1: /first  file", "Config source 2: /second",
		"Effective context from:\n    Config source 2", "Cluster from: Config source 1", "Activation: KUBECONFIG"} {
		_, rest, ok := strings.Cut(text, part)
		if !ok {
			t.Fatalf("缺少或顺序错误 %q：%q", part, out.String())
		}
		text = rest
	}
}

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
		cmd := New(Options{Reader: reader, Output: output.New(&out, nil, i18n.English)})
		cmd.SetArgs([]string{tc.flag})
		if err := cmd.Execute(); err != nil || reader.env != "first:second" || out.String() != tc.want {
			t.Fatalf("%s: env=%q output=%q err=%v", tc.flag, reader.env, out.String(), err)
		}
	}
}
