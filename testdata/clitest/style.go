// Package clitest 提供跨命令的终端输出断言辅助函数。
package clitest

import "strings"

// 只去掉约定的样式，保留意外转义序列供布局断言发现。
var styles = strings.NewReplacer(
	"\x1b[0m", "", "\x1b[1m", "", "\x1b[2m", "",
	"\x1b[31m", "", "\x1b[32m", "", "\x1b[33m", "", "\x1b[36m", "",
)

func Plain(s string) string { return styles.Replace(s) }
