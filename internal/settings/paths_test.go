package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathsRelativeOverridesDoNotCreateDirectories(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", "preferences")
	t.Setenv("KUBENAV_HOME", "data/../current library")
	t.Setenv("KSWITCH_HOME", "legacy")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home, config, library, err := ResolvePaths()
	if err != nil || home != filepath.Join(root, "home") || config != filepath.Join(cwd, "preferences", "kswitch") || library != filepath.Join(cwd, "current library") {
		t.Fatalf("相对目录解析错误：%q %q %q %v", home, config, library, err)
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatalf("解析路径不应初始化目录：%v %v", files, err)
	}
}

func TestResolvePathsRequiresHomeEvenWithOverrides(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("KUBENAV_HOME", root)
	t.Setenv("KSWITCH_HOME", root)
	if home, config, library, err := ResolvePaths(); err == nil || home != "" || config != "" || library != "" {
		t.Fatalf("缺少 HOME 时应停止解析：%q %q %q %v", home, config, library, err)
	}
}

func TestLibraryRootKeepsExistingPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	defaultRoot := filepath.Join(home, ".config", "kswitch")
	xdg := filepath.Join(home, "xdg")
	xdgRoot := filepath.Join(xdg, "kswitch")
	legacy := filepath.Join(home, "legacy-library")
	override := filepath.Join(home, "new-library")

	for _, tc := range []struct {
		name, xdgHome, kubenavHome, kswitchHome string
		wantConfig, wantLibrary                 string
	}{
		{name: "home default", wantConfig: defaultRoot, wantLibrary: defaultRoot},
		{name: "XDG default", xdgHome: xdg, wantConfig: xdgRoot, wantLibrary: xdgRoot},
		{name: "legacy override", xdgHome: xdg, kswitchHome: legacy, wantConfig: xdgRoot, wantLibrary: legacy},
		{name: "new override", kubenavHome: override, wantConfig: defaultRoot, wantLibrary: override},
		{name: "new override takes precedence", kubenavHome: override, kswitchHome: legacy, wantConfig: defaultRoot, wantLibrary: override},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", tc.xdgHome)
			t.Setenv("KUBENAV_HOME", tc.kubenavHome)
			t.Setenv("KSWITCH_HOME", tc.kswitchHome)
			_, configRoot, libraryRoot, err := ResolvePaths()
			if err != nil || configRoot != tc.wantConfig || libraryRoot != tc.wantLibrary {
				t.Fatalf("paths = (config %q, library %q, %v), want (config %q, library %q)", configRoot, libraryRoot, err, tc.wantConfig, tc.wantLibrary)
			}
		})
	}
}
