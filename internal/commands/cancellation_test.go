package commands

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/hzhq1255/kubenav/internal/interaction"
	"github.com/hzhq1255/kubenav/internal/storage"
	"github.com/hzhq1255/kubenav/testdata/clitest"
	"github.com/hzhq1255/kubenav/testdata/commandtest"
)

// 跨命令工作流检查退出码和文件状态；这里直接核对本地化、分派后的原始错误。
func TestRootPreservesConfirmationCancellation(t *testing.T) {
	env := commandtest.Isolate(t)
	source := filepath.Join(env.Home, "source")
	bundle := filepath.Join(env.Home, "backup.tar.gz")
	clitest.Put(t, source, commandtest.Config("https://example.invalid", "original")+`- name: secondary
  context: {cluster: cluster, user: operator, namespace: other}
`)
	if _, err := attempt("all\n\n\n\n\n/cancel\n", "import", source); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("导入表单取消：%v", err)
	}
	clitest.Put(t, source, commandtest.Config("https://example.invalid", "original"))
	invoke(t, "y\n", "import", "--no-edit", source)
	id := commandtest.Entries(t, env.Store)[0].ID
	invoke(t, "", "backup", bundle)
	settings := filepath.Join(env.Home, "settings-only")
	clitest.Put(t, filepath.Join(settings, storage.SettingsFilename), `{"language":"en"}`)
	clitest.Put(t, source, commandtest.Config("https://example.invalid", "updated"))
	for _, args := range [][]string{
		{"restore", "--to", filepath.Join(env.Home, "absent"), bundle},
		{"restore", "--to", settings, bundle},
		{"rm", id},
		{"import", "--refresh", "--no-edit", source},
	} {
		if _, err := attempt("n\n", args...); !errors.Is(err, interaction.ErrCancelled) {
			t.Fatalf("%v: %v", args, err)
		}
	}
	other := filepath.Join(env.Home, "other")
	clitest.Put(t, other, commandtest.Config("https://other.invalid", "other"))
	invoke(t, "y\n", "import", "--no-edit", "--name", "source", other)
	if _, err := attempt("q\n", "use", "source"); !errors.Is(err, interaction.ErrCancelled) {
		t.Fatalf("同名选择取消：%v", err)
	}
}
