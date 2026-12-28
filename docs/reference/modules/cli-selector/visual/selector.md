# 终端视觉基线

> 核对基准：2026-12-28 / 0.6.0 E1j CLI 选择器，画面对照 bce6e13

## 全局默认 · 选择环境

入口：`kubenav`、`kubenav use` 或 `kn`。画面来自中文全屏选择器首帧。第一、二项共用一个 API 地址，`>` 停在第一项，`*` 指向第二项。最后一项省略分组和标签，使用隐式命名空间。数据均为合成样例。

### 60 × 15

```text
全局默认 · 选择环境
1–3 / 3  * 表示全局默认
       名称
  >    华东-01
    *  华东-02
       west
  所选环境  ·  Tab 完整详情
    API 地址：https://east.example.invalid:6443
    上下文：east-admin





Enter 确认  Esc 取消  ? 帮助  / 搜索
```

### 80 × 15

```text
全局默认 · 选择环境
1–3 / 3  * 表示全局默认
       名称            上下文
  >    华东-01         east-admin
    *  华东-02         east-reader
       west            west-admin
  所选环境  ·  Tab 完整详情
    API 地址：https://east.example.invalid:6443
    命名空间：gateway





Enter 确认  Esc 取消  ? 帮助  / 搜索
```

### 120 × 15

```text
全局默认 · 选择环境
1–3 / 3  * 表示全局默认
       名称        API 地址                           上下文       命名空间         用户引用
  >    华东-01     https://east.example.invalid:6443  east-admin   gateway          deployer
    *  华东-02     https://east.example.invalid:6443  east-reader  sandbox          reader
       west        https://west.example.invalid:6443  west-admin   default（隐式）  admin
  Tab 完整详情







Enter 确认  Esc 取消  ? 帮助  / 搜索
```

### 275 × 15

```text
全局默认 · 选择环境
1–3 / 3  * 表示全局默认
       名称        API 地址                           上下文       命名空间         用户引用    分组        标签
  >    华东-01     https://east.example.invalid:6443  east-admin   gateway          deployer    平台        网关, 预发布, blue-green
    *  华东-02     https://east.example.invalid:6443  east-reader  sandbox          reader      研发        dev
       west        https://west.example.invalid:6443  west-admin   default（隐式）  admin       —           —
  Tab 完整详情







Enter 确认  Esc 取消  ? 帮助  / 搜索
```

## 复核方法

在仓库根运行 `go test ./internal/cli/selector -run '^TestSelectorVisualBaseline$' -count=1`。[测试](../../../../../internal/cli/selector/selector_baseline_test.go)用固定尺寸的模拟终端绘制真实选择器，逐行去掉行尾空格，保留空行、列间距和页脚位置。差异会打印实际画面。先判断变化是否符合[设计规范](../../../../design.md)，确认后再更新对应代码块和核对基准。

文本快照使用 `NO_COLOR`。运行 `go test ./internal/terminal -run '^TestPicker(LayoutsAndStyles|FitsShortColumnsAndLongTags)$' -count=1` 复核颜色和布局：

- 有色终端的 `>` 和焦点名称用青色，名称加粗并加下划线。禁色时保留标记、加粗和下划线。背景跟随终端主题。
- 60、80 列在摘要补充当前行缺少的信息。120、275 列的这组样例只需提示 `Tab 完整详情`。
- 275 列检查第一行的标签是否完整，以及焦点移动前后各列是否对齐。右侧可以留空。

键盘操作与取消行为见[切换契约](../../../cli/use.md#选择器与行式回退)。机器输出另做跨版本对照。
