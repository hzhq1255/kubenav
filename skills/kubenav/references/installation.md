# 安装 kubenav

本技能只描述 `kubenav` 的命令行为，不包含二进制。使用前先确认它已经安装；下面的步骤适用于 macOS 与 Linux。

## 1. 先检查

```sh
command -v kubenav
kubenav --help
```

用 `kubenav --help` 和 `kubenav COMMAND -h` 逐项确认当前版本提供的能力。

升级到 0.5 前，先退出旧版 `shell` 会话，等 `run` 结束，并关闭仍在使用该库的旧版进程。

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

要求 Go 1.26.12 或更高版本，常规构建不需要 C 编译器。

先用 `go version` 检查实际工具链。Go 1.27 分支需使用 1.27.5 或更新补丁才能包含本次安全修复。`go.mod` 不会自动降级较新的编译器；如需与本版发布构建一致，可用 `GOTOOLCHAIN=go1.26.12 make install`，本机缺少该工具链时 Go 可能联网下载。

```sh
git clone https://github.com/hzhq1255/kubenav.git
cd kubenav
make install
```

`make install` 默认安装到 `~/.local/bin`，可用 `BINDIR=/path/to/bin` 改变位置。等价的直接构建：

```sh
install -d "$HOME/.local/bin"
CGO_ENABLED=0 go build -mod=readonly -o "$HOME/.local/bin/kubenav" ./cmd/kubenav
```

也可以：

```sh
CGO_ENABLED=0 go install github.com/hzhq1255/kubenav/cmd/kubenav@latest
```

`go install` 会放到 `GOBIN` 或 `$(go env GOPATH)/bin`，同样需要确保该目录在 `PATH` 中。

## 4. zsh 集成（可选）

`shell` 和 `run` 可直接使用二进制。插件提供 `kn` 快捷入口及补全，升级后重开终端以卸载旧包装函数。

发布归档只含二进制。先从与二进制相同标签的 [KubeNav 源码](https://github.com/hzhq1255/kubenav/releases)取得根目录的 `kubenav.plugin.zsh`，在该目录执行下面的安装命令。两种方式只选一种。先确认安装位置和启动文件修改范围，不自动改用户的 `.zshrc`。

### 原生 zsh

```zsh
dest="${XDG_CONFIG_HOME:-$HOME/.config}/zsh/plugins/kubenav"
```

### Oh My Zsh

在已加载 Oh My Zsh 的终端中设置目标目录：

```zsh
dest="${ZSH_CUSTOM:-${ZSH:-$HOME/.oh-my-zsh}/custom}/plugins/kubenav"
```

### 复制文件与更新

确认 `dest` 是预期的自有目录。若旧安装的目录或插件文件是软链，先查看 `ls -ld` 和 `readlink`，确认后将链接本身移到插件目录外备份，再重新安装。不要沿软链覆盖源码。下面的命令在子 Shell 中执行，更新时保留旧文件副本。

```zsh
(
  set -eu
  : "${dest:?请先选择安装目录}"
  target="$dest/kubenav.plugin.zsh"
  [[ -f ./kubenav.plugin.zsh && ! -L $dest && ! -L $target ]] || {
    print -u2 '请检查来源文件或目标软链'
    exit 1
  }
  mkdir -p "$dest"
  if [[ -e $target ]]; then
    [[ -f $target ]] || exit 1
    backup=$(mktemp "$target.bak.XXXXXXXX")
    cp -p "$target" "$backup"
    print -r -- "备份：$backup"
  fi
  install -m 0644 ./kubenav.plugin.zsh "$target"
)
```

### 启用与验证

原生 zsh：在 `~/.zshrc` 中完成 `compinit` 后加载。已有补全初始化时只需最后一行。

```zsh
autoload -Uz compinit
compinit
source "${XDG_CONFIG_HOME:-$HOME/.config}/zsh/plugins/kubenav/kubenav.plugin.zsh"
```

Oh My Zsh：在加载 `oh-my-zsh.sh` **之前**向现有 `plugins=(...)` 加入 `kubenav`，保留其他插件。也可以在该数组定义后追加：

```zsh
plugins+=(kubenav)
```

若 `kn` 已占用，在加载插件前设 `KUBENAV_ALIAS=knav`。旧 `kswitch` 用户先核对旧插件的快捷命令和提示符依赖，经确认后停用旧加载行；保留旧配置库。新开终端，执行 `whence -w kubenav kn` 和 `kn --help`（改名后替换 `kn`），检查 `kubenav` 仍是外部命令、快捷入口为函数。用 `kubenav <Tab>` 检查补全。

卸载时移除对应的加载行或插件名，确认路径后只移走独立安装的 `kubenav.plugin.zsh`，重开终端。二进制、配置库和备份独立保留。提示符集成见 [Oh My Posh](oh-my-posh.md)。

## 5. 验证

```sh
kubenav --help
kubenav ls --schema
```

先用 `kubenav ls --schema` 离线验证，确认能输出 JSON Schema。它不会打开或创建配置库。

确认可以迁移后再执行 `kubenav ls`。0.5 首次正常打开 v1 或 v2 库时，会先生成并验证 `backups/pre-migration-v*-*.tgz`（v1 归档），再将活动库升级到 v3。

回退时保留升级后的库，用旧版程序将迁前归档恢复到另一个空目录。恢复结果只包含快照生成时的数据，快照生成后到回退前的修改不会随之恢复。0.5 的普通备份为 v2 归档，0.3 和 0.4 无法读取。凭据保护和恢复步骤见[安全与恢复](safety.md#安全与恢复)。

## 常见问题

| 现象 | 处理 |
| --- | --- |
| `command not found: kubenav` | 把安装目录加入 `PATH`，或重新登录 shell |
| 校验和不匹配 | 删除下载文件后重试；不要运行校验失败的归档 |
| 构建报 CGO 或 `gcc` 错误 | 核对源码版本和 `CGO_ENABLED=0`，或改用发布二进制 |
| GitHub API 限流或离线 | 固定一个版本标签，按 `kubenav_<tag>_<os>_<arch>.tar.gz` 直接拼下载地址 |
| macOS 提示无法打开 | 确认来源可信后执行 `xattr -d com.apple.quarantine ~/.local/bin/kubenav` |
| 缺少本技能提到的命令 | 安装的是旧版本，用相同方式升级；`kubenav` 没有自更新命令 |
