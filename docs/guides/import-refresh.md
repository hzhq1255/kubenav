# 导入与刷新

> 核对基准：2026-12-31 / 0.7.0 刷新确认

从可信文件中选取 context。输入可包含多个 context，每个选中的 context 独立成为一个受管条目。

不确定完整路径时，运行 `kubenav import`，选 `1`。例如要导入 `本地 配置/team one/demo file.yaml`，输入 `本` 后按 `Tab`，补出目录后继续输入 `te`，再按 `Tab`。如果匹配多项，继续输入以缩小范围。路径中的空格直接输入。按 `Enter` 继续，`Esc` 取消。TUI 按 `a` 选择本地文件后也可这样操作。

```sh
kubenav import ./team.yaml --context dev --no-edit
kubenav ls -o json
```

在预览中核对来源和 API 地址。CLI 最后一步输入 `y` 写入，直接回车取消整批。`--no-edit` 仅跳过元数据编辑。首次导入不会切换默认环境。

来源轮换后，在原目录使用相同文件名和 context 刷新：

```sh
kubenav import --refresh --context dev ./team.yaml
kubenav show "$ID" -o json
```

如果之前只在本地执行过 `kubenav ns`，也要比较刷新前后的命名空间。来源中未指定命名空间时，刷新可能把本地设置改回隐式 `default`。确认前核对全局默认和直接引用该文件的终端；不想替换就取消。

在 `tui` 按 `R` 后，用 `PgDn` 逐页查看长地址。看到「请核对 API 地址后再确认」时，尚未写入；先核对新旧地址，再选择刷新或按 `Esc` 取消。

将 `ID` 设为前一步记录的值。核对 `context`、`server`、`configProblem` 和 `source`。若未识别为刷新，先取消并核对来源。已有会话不会自动改用新凭据，在会话内执行 `kubenav use "$ID"` 重新生成副本。
