package commands

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/locale"
	"github.com/hzhq1255/kubenav/testdata/clitest"
)

// 在编号菜单输出后、读取答复前，让另一调用修改展示过的条目。
type pickerAnswer struct {
	before func()
	*strings.Reader
}

func (r *pickerAnswer) Read(p []byte) (int, error) {
	if r.before != nil {
		r.before()
		r.before = nil
	}
	return r.Reader.Read(p)
}

func TestNumberedPickerRejectsChangedTarget(t *testing.T) {
	unsetShellMarker(t)
	for _, args := range [][]string{{"use"}, {"__kn_env", "select"}, {"shell", "--shell", "/usr/bin/false"}} {
		for _, change := range []string{"rename", "refresh"} {
			t.Run(args[0]+"/"+change, func(t *testing.T) {
				env, _, path := importListFixtures(t)
				t.Setenv("TMPDIR", env.Home)
				invoke(t, "", "use", "Alpha")
				a := testApp(env, locale.English)
				initial := a.environment.DefaultID()
				id, err := a.exact("Beta")
				if err != nil {
					t.Fatal(err)
				}
				var out, diag bytes.Buffer
				answer := &pickerAnswer{Reader: strings.NewReader("2\n"), before: func() {
					if !strings.Contains(diag.String(), "beta.example.invalid") {
						t.Fatal("尚未展示目标")
					}
					if change == "refresh" {
						clitest.Put(t, path, namedConfig("beta-ctx", "https://changed.invalid", "prod"))
						invoke(t, "y\n", "import", "--refresh", "--no-edit", path)
						return
					}
					item, err := a.directory.Item(id)
					if err != nil {
						t.Fatal(err)
					}
					edit := item.Metadata()
					edit.Name = "生产禁用"
					if err := a.directory.Edit(item.Entry, edit); err != nil {
						t.Fatal(err)
					}
				}}
				code := Execute(args, answer, &out, &diag)
				if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "switch target changed") || a.environment.DefaultID() != initial {
					t.Fatalf("过期目标未被拒绝：code=%d stdout=%q stderr=%q", code, out.String(), diag.String())
				}
			})
		}
	}
}
