package settings

import (
	"os"
	"path/filepath"
)

// ResolvePaths 只解析用户主目录、配置目录和活动库路径，不初始化目录。
func ResolvePaths() (home, configRoot, root string, err error) {
	home, err = os.UserHomeDir()
	if err != nil {
		return "", "", "", err
	}
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	// 保留旧目录，已有配置库与语言设置无需迁移。
	configRoot, err = filepath.Abs(filepath.Join(configHome, "kswitch"))
	if err != nil {
		return "", "", "", err
	}
	root = os.Getenv("KUBENAV_HOME")
	if root == "" {
		root = os.Getenv("KSWITCH_HOME")
	}
	if root == "" {
		root = configRoot
	}
	root, err = filepath.Abs(root)
	return home, configRoot, root, err
}
