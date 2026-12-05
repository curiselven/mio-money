#!/bin/sh
# 唯一的检查入口：AGENTS.md 只指向这里，避免命令清单漂移。
set -eu
cd "$(dirname "$0")/.."

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "gofmt 未格式化：" >&2
  echo "$unformatted" >&2
  exit 1
fi

GOPROXY=off go vet ./...
GOPROXY=off go test ./...

build_dir=$(mktemp -d)
trap 'rm -rf "$build_dir"' EXIT
GOPROXY=off go build -o "$build_dir" ./cmd/mio-desktop ./cmd/mio

node --input-type=module --check < cmd/mio-desktop/assets/app.js
node --test cmd/mio-desktop/assets/*.test.mjs
node --test scripts/lint-ui-tokens.test.mjs
node scripts/lint-ui-tokens.mjs
