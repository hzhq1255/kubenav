#!/usr/bin/env bash
# 固定历史源码；不使用 PATH 中已安装的产品二进制。
set -euo pipefail
old=459ce6a28aa15e07f26ffd42233bcc40d1b40985
v2=88bd4cdc152481ad2ab8d8fa9327c3190ad016ce
prev=0fb12330bd66bafff7a5844ed87ebc0392ce776c
for rev in "$old" "$v2" "$prev"; do
  git cat-file -e "${rev}^{commit}" || { echo "缺少历史提交 ${rev}，请补齐 Git 历史" >&2; exit 1; }
done
git diff --exit-code "$v2" "$prev" -- cmd internal go.mod go.sum kubenav.plugin.zsh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/kn.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
export CGO_ENABLED=0 GOWORK=off
go=${GO:-go}
for rev in "$old" "$prev"; do
  mkdir "$tmp/$rev"
  git archive "$rev" cmd internal go.mod go.sum | tar -xf - -C "$tmp/$rev"
  cgo=0
  if [[ $rev == "$old" ]]; then cgo=1; fi
  if [[ $1 == prepare ]]; then
    (cd "$tmp/$rev" && "$go" mod download)
  else
    (cd "$tmp/$rev" && CGO_ENABLED=$cgo "$go" build -mod=readonly -o "$tmp/$rev.bin" ./cmd/kubenav)
  fi
done
if [[ $1 == prepare ]]; then exit 0; fi

cov="$tmp/coverage"
mode=$1
set --
if [[ $mode == coverage ]]; then
  mkdir -p "$cov/raw" "$cov/shell" "$cov/shell-alpha" "$cov/shell-beta"
  # 先展开同一份包清单，避免仅由测试导入的 testdata 夹具只出现在单测分母。
  packages=$("$go" list -mod=readonly ./... | paste -sd, -)
  "$go" test -mod=readonly -count=1 -covermode=set -coverpkg="$packages" -coverprofile="$cov/unit.out" ./...
  set -- -cover -covermode=set -coverpkg="$packages"
  export GOCOVERDIR="$cov/raw"
fi
"$go" build -mod=readonly "$@" -o "$tmp/kubenav" ./cmd/kubenav
python3 -B tests/e2e.py --strict --binary "$tmp/kubenav" --baseline "$tmp/$old.bin" --previous "$tmp/$prev.bin"
if [[ $mode != coverage ]]; then
  zsh -f tests/shell.zsh "$tmp/kubenav"
  exit 0
fi
GOCOVERDIR="$cov/shell" zsh -f tests/shell.zsh "$tmp/kubenav" "$cov/shell" 2>&1 | tee "$cov/shell.log"
if grep -Eq 'coverage (meta-data|counter data) emit failed' "$cov/shell.log"; then
  echo "zsh 覆盖率写入失败" >&2
  exit 1
fi
"$go" tool covdata textfmt -i="$cov/raw" -o="$cov/e2e.out"
"$go" tool covdata textfmt -i="$cov/shell,$cov/shell-alpha,$cov/shell-beta" -o="$cov/zsh.out"
out=${COVERAGE_DIR:-results/coverage}
mkdir -p "$out"
cp "$cov"/*.out "$out/"
"$go" env -json GOOS GOARCH GOVERSION CGO_ENABLED > "$out/toolchain.json"
set -- "$out"
if [[ -n ${COVERAGE_BASE:-} ]]; then
  git diff --no-renames -U0 "$COVERAGE_BASE" -- cmd internal > "$out/changes.diff"
  set -- "$@" --diff "$out/changes.diff"
fi
if [[ -n ${COVERAGE_BASELINE:-} ]]; then set -- "$@" --baseline "$COVERAGE_BASELINE"; fi
if [[ ${COVERAGE_STRICT:-0} == 1 ]]; then set -- "$@" --strict; fi
python3 -B tests/coverage.py "$@"
"$go" tool cover -html="$out/combined.out" -o "$out/combined.html"
