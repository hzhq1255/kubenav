# 安装 kubenav

本技能只描述 `kubenav` 的命令行为，不包含二进制。使用前先确认它已经安装；下面的步骤适用于 macOS 与 Linux。

## 1. 先检查

```sh
command -v kubenav
kubenav help
```

`kubenav` 没有 `--version` 选项，`kubenav help` 成功只说明二进制可以执行。判断版本是否支持本技能的命令，直接看 help 中是否存在对应命令和选项；缺失时按旧版本处理。

## 2. 安装发布二进制（推荐）

发布页：<https://github.com/hzhq1255/kubenav/releases>

```sh
set -eu

os=$(uname -s | tr 'A-Z' 'a-z')
machine=$(uname -m)
case "$os" in
  darwin|linux) ;;
  *) echo "unsupported OS: $os" >&2; exit 1 ;;
esac
case "$machine" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "unsupported architecture: $machine" >&2; exit 1 ;;
esac

tag=$(curl -fsSL https://api.github.com/repos/hzhq1255/kubenav/releases/latest \
  | grep -o '"tag_name": *"[^"]*"' | head -1 | cut -d'"' -f4)
[ -n "$tag" ] || { echo "cannot resolve the latest release" >&2; exit 1; }

asset="kubenav_${tag}_${os}_${arch}.tar.gz"
base="https://github.com/hzhq1255/kubenav/releases/download/${tag}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$base/$asset" -o "$tmp/$asset"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"

expected=$(awk -v name="$asset" '$2 == name {print $1}' "$tmp/checksums.txt")
if command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
else
  actual=$(sha256sum "$tmp/$asset" | awk '{print $1}')
fi
[ -n "$expected" ] && [ "$expected" = "$actual" ] || {
  echo "checksum mismatch; do not run the archive" >&2
  exit 1
}

tar -xzf "$tmp/$asset" -C "$tmp" kubenav
install -d "$HOME/.local/bin"
install -m 0755 "$tmp/kubenav" "$HOME/.local/bin/kubenav"
```

确认 `~/.local/bin` 在 `PATH` 中；没有的话，在 shell 配置里加入：

```sh
export PATH="$HOME/.local/bin:$PATH"
```

安装不需要 `sudo`，只写入当前用户目录。

## 3. 从源码安装

要求 Go 1.25 或更高版本，并启用 CGO。SQLite 驱动需要 C 编译器：macOS 安装 Xcode Command Line Tools，Debian/Ubuntu 安装 `build-essential`。

```sh
git clone https://github.com/hzhq1255/kubenav.git
cd kubenav
make install
```

`make install` 默认安装到 `~/.local/bin`，可用 `BINDIR=/path/to/bin` 改变位置。等价的直接构建：

```sh
install -d "$HOME/.local/bin"
CGO_ENABLED=1 go build -mod=readonly -o "$HOME/.local/bin/kubenav" ./cmd/kubenav
```

也可以：

```sh
CGO_ENABLED=1 go install github.com/hzhq1255/kubenav/cmd/kubenav@latest
```

`go install` 会放到 `GOBIN` 或 `$(go env GOPATH)/bin`，同样需要确保该目录在 `PATH` 中。

## 4. zsh 集成（可选）

`-e` 会话切换、补全和 `KUBE_PS1_*` 提示符变量需要 `kubenav.plugin.zsh`。只安装二进制时，`kubenav -e NAME` 仍会打印校验后的路径，但不会改变当前 shell。

从源码仓库加载：

```zsh
source /path/to/kubenav/kubenav.plugin.zsh
```

使用 Oh My Zsh 时，把仓库放到自定义插件目录：

```sh
ln -s /path/to/kubenav "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/plugins/kubenav"
```

然后在 `~/.zshrc` 的 `plugins=(...)` 中加入 `kubenav`，放在旧的 kube-ps1/kswitch 插件之后。

## 5. 验证

```sh
kubenav help
kubenav ls
```

`kubenav ls` 会打开或创建配置库；只读列表即可，不必执行切换。

## 常见问题

| 现象 | 处理 |
| --- | --- |
| `command not found: kubenav` | 把安装目录加入 `PATH`，或重新登录 shell |
| 校验和不匹配 | 删除下载文件后重试；不要运行校验失败的归档 |
| 构建报 CGO 或 `gcc` 错误 | 安装 C 编译器，或改用发布二进制 |
| GitHub API 限流或离线 | 固定一个版本标签，按 `kubenav_<tag>_<os>_<arch>.tar.gz` 直接拼下载地址 |
| macOS 提示无法打开 | 确认来源可信后执行 `xattr -d com.apple.quarantine ~/.local/bin/kubenav` |
| 缺少本技能提到的命令 | 安装的是旧版本，用相同方式升级；`kubenav` 没有自更新命令 |
