# CLI 控制台

> 核对基准：2026-12-31 / 0.7.0 导入确认

`ConfirmImport` 在普通交互终端分行写出确认问题和操作提示，两次写入都成功才读答案。其他输出沿用 `Confirm` 的 `[y/N]`。两条路径共用答案判定。

`internal/cli/console` 处理 CLI 的行式输入和导入路径编辑。[命令根包](commands.md)传入缓冲输入、提示流和语言。业务命令决定何时提问、确认或提交。

## 行式输入

- `Console.Ask` 按终端宽度折行，提示写入失败时不读取答案。读取一行后去除两端空白。EOF 前已有内容时返回最后一行，无内容时返回 `interaction.ErrCancelled`。
- `Console.Confirm` 接受 `y`、`yes`，忽略大小写。简体中文还接受 `是`。空答案或其他内容取消操作。需要预览时，命令先检查[预览写入结果](cli-output.md)。
- `MenuInput` 每次最多向底层读取一个字节。shell 菜单、SSH 临时选择器和路径编辑使用它，保留后续确认或子进程需要的输入。

## 管理信息表单

[编辑](../cli/edit.md)的 `MetadataForm` 与[导入](../cli/import.md)的 `ImportForm` 共用字段输入。导入时仅有尺寸的非 `dumb` 终端显示批量进度和取消范围。依次读取名称、分组、标签和描述。名称读完立即调用 `model.Metadata.Validate`；标签由 `interaction.ParseTags` 去空、去重，保留首次出现顺序。

回车保留原值，`-` 清空字段，`/cancel` 终止表单。分组和标签支持 `?关键词`，按忽略大小写的子串匹配候选，展示后重新提问。表单只修改调用方传入的草稿；调用方仅在成功后继续预览和确认。

## 本地路径

`AskLocalImportPath` 要求输入与提示流指向同一前台终端，且 `TERM` 不是 `dumb`。不满足时调用 `Ask`。进入逐键编辑后，只有识别出成对的粘贴控制序列才开启括号粘贴。退出时恢复终端属性并关闭已启用的粘贴模式。

路径编辑与全屏弹窗共用 [ui/completion](completion.md) 的本地扫描名额。取消输入无需等待慢目录扫描结束。补全与粘贴限制见[导入契约](../cli/import.md)。

## SSH 交接

`CanAuthenticateSSH` 检查输入、输出是否为真实终端以及进程是否处于控制终端前台。CLI 使用 stdin 和 stderr，全屏入口通过回调检查 stdin 和 stdout。`AuthenticateSSH` 在交接前保存控制终端属性，建连返回后调用 `RestoreSSHState`，再次核对前台进程组并恢复属性。全屏应用自行协调屏幕暂停和恢复。

`Console.SSHChoice` 为文件输入创建临时控制台副本。先消费已有缓冲，等待新数据时检查取消信号。每次最多从原缓冲读取一个字节，避免提前取走写入确认。

## 验证

`go test -race ./internal/cli/console ./internal/commands -run 'Form|Edit|Path|Import|Confirm|Shell|SSH'` 覆盖表单候选、行式回退、双语确认、输入预读、粘贴、取消和共享扫描名额。终端模式恢复另用前台伪终端核对。
