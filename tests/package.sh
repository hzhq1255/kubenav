#!/bin/sh
# PR 和标签发布使用同一套交叉构建参数与归档布局。
set -eu
mkdir -p dist
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/kubenav ./cmd/kubenav
tar -C dist -czf "dist/kubenav_${TAG}_${GOOS}_${GOARCH}.tar.gz" kubenav
