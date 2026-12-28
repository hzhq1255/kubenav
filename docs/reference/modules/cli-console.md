# CLI 控制台

> 核对基准：2026-12-28 / 0.6.0 E1k CLI 控制台

`internal/cli/console` 处理 CLI 的行式输入和导入路径编辑。[终端](terminal.md)传入缓冲输入、提示流和语言。业务命令决定何时提问、确认或提交。

## 行式输入

- `Console.Ask` 按终端宽度折行，提示写入失败时不读取答案。读取一行后去除两端空白。EOF 前已有内容时返回最后一行，无内容时返回 `interaction.ErrCancelled`。
- `Console.Confirm` 接受 `y`、`yes`，忽略大小写。简体中文还接受 `是`。空答案或其他内容取消操作。需要预览时，命令先检查[预览写入结果](cli-view.md)。
- `MenuInput` 每次最多向底层读取一个字节。shell 菜单、SSH 临时选择器和路径编辑使用它，保留后续确认或子进程需要的输入。

## 本地路径

`AskLocalImportPath` 要求输入与提示流指向同一前台终端，且 `TERM` 不是 `dumb`。不满足时调用 `Ask`。进入逐键编辑后，只有识别出成对的粘贴控制序列才开启括号粘贴。退出时恢复终端属性并关闭已启用的粘贴模式。

路径编辑与全屏弹窗共用 [presentation](presentation.md) 的本地扫描名额。取消输入无需等待慢目录扫描结束。补全与粘贴限制见[导入契约](../cli/import.md)。

## 验证

`go test -race ./internal/cli/console ./internal/terminal -run 'Path|Import|Confirm|Shell|SSH'` 覆盖行式回退、双语确认、输入预读、粘贴、取消和共享扫描名额。终端模式恢复另用前台伪终端核对。
