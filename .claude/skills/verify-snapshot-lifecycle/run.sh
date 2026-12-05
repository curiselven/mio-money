#!/usr/bin/env bash
set -euo pipefail

skill_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cache="${MIO_VERIFY_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/mio-money-verify}"

TLA_VERSION=1.7.4
TLA_SHA256=936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88
TLA_URL="https://github.com/tlaplus/tlaplus/releases/download/v${TLA_VERSION}/tla2tools.jar"

TEMURIN_VERSION=21.0.13.1+2
TEMURIN_NAME="OpenJDK21U-jre_aarch64_mac_hotspot_21.0.13.1_2.tar.gz"
TEMURIN_SHA256=848feb1906c7de79de4f8391636042193fbd46eff86e26299506c4656f62c260
TEMURIN_URL="https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13.1%2B2/${TEMURIN_NAME}"

config="$skill_dir/snapshot_lifecycle-current.cfg"
case "${1:-}" in
  "") ;;
  --fixed) config="$skill_dir/snapshot_lifecycle-fixed.cfg" ;;
  *) echo "用法：$0 [--fixed]" >&2; exit 2 ;;
esac

mkdir -p "$cache"

fetch() { # url dest sha256
  local url="$1" dest="$2" sha="$3" tmp
  if [[ -f "$dest" ]]; then
    if echo "$sha  $dest" | shasum -a 256 -c - >/dev/null 2>&1; then
      return 0
    fi
    rm -f "$dest"
  fi
  echo "下载 $(basename "$dest") ..." >&2
  tmp="$dest.part.$$"
  curl -fsSL --retry 3 --max-time 600 "$url" -o "$tmp"
  if ! echo "$sha  $tmp" | shasum -a 256 -c - >/dev/null; then
    rm -f "$tmp"
    echo "SHA-256 校验失败：$(basename "$dest")" >&2
    exit 1
  fi
  mv "$tmp" "$dest"
}

java_bin=""
if [[ -n "${JAVA_HOME:-}" && -x "$JAVA_HOME/bin/java" ]]; then
  java_bin="$JAVA_HOME/bin/java"
elif command -v java >/dev/null 2>&1 && java -version >/dev/null 2>&1; then
  java_bin="$(command -v java)"
fi

if [[ -z "$java_bin" ]]; then
  if [[ "$(uname -s)" != "Darwin" || "$(uname -m)" != "arm64" ]]; then
    echo "没有可用的 Java。请设置 JAVA_HOME，或在本机安装 JRE 21。" >&2
    exit 2
  fi
  jre_home="$cache/temurin-$TEMURIN_VERSION/Contents/Home"
  if [[ ! -x "$jre_home/bin/java" ]]; then
    archive="$cache/$TEMURIN_NAME"
    fetch "$TEMURIN_URL" "$archive" "$TEMURIN_SHA256"
    extract="$cache/temurin-$TEMURIN_VERSION.tmp.$$"
    rm -rf "$extract"
    mkdir -p "$extract"
    tar -xzf "$archive" -C "$extract"
    rm -rf "$cache/temurin-$TEMURIN_VERSION"
    mv "$extract/jdk-21.0.13.1+2-jre" "$cache/temurin-$TEMURIN_VERSION"
    rmdir "$extract"
  fi
  java_bin="$jre_home/bin/java"
fi

jar="$cache/tla2tools-$TLA_VERSION.jar"
fetch "$TLA_URL" "$jar" "$TLA_SHA256"

metadir="$cache/tlc-metadir-$TLA_VERSION"
mkdir -p "$metadir"

echo "TLC $TLA_VERSION · $(basename "$config")" >&2
exec "$java_bin" -XX:+UseParallelGC -cp "$jar" tlc2.TLC \
  -config "$config" -metadir "$metadir" -workers auto \
  "$skill_dir/snapshot_lifecycle.tla"
