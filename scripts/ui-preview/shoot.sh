#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
out="${1:-${OUT:-./shots}}"
mkdir -p "$out"
out="$(cd "$out" && pwd)"

chrome="${CHROME:-}"
if [[ -n "$chrome" ]]; then
  if [[ ! -x "$chrome" ]]; then
    echo "CHROME 不可执行：$chrome" >&2
    exit 1
  fi
else
  for candidate in \
    google-chrome \
    chromium \
    chromium-browser \
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    "/Applications/Chromium.app/Contents/MacOS/Chromium"; do
    if [[ -x "$candidate" ]]; then
      chrome="$candidate"
      break
    fi
    if command -v "$candidate" >/dev/null 2>&1; then
      chrome="$(command -v "$candidate")"
      break
    fi
  done
fi
if [[ -z "$chrome" ]]; then
  echo "找不到 Chrome/Chromium；用 CHROME=/path/to/chrome 指定" >&2
  exit 1
fi

site="$("$root/scripts/ui-preview/build.sh")"
shot_timeout="${SHOT_TIMEOUT:-30}"
case "$shot_timeout" in
  ''|*[!0-9]*|0*)
    echo "SHOT_TIMEOUT 必须是正整数：$shot_timeout" >&2
    exit 1
    ;;
esac
extra_chrome_flags="${EXTRA_CHROME_FLAGS:-}"
port="$(python3 - <<'PY'
import socket

sock = socket.socket()
sock.bind(("127.0.0.1", 0))
print(sock.getsockname()[1])
sock.close()
PY
)"
server_log="$(mktemp "${TMPDIR:-/tmp}/mio-ui-preview-server.XXXXXX")"
dom="$(mktemp "${TMPDIR:-/tmp}/mio-ui-preview-dom.XXXXXX")"

python3 -m http.server "$port" --bind 127.0.0.1 --directory "$site" >"$server_log" 2>&1 &
server_pid=$!

cleanup() {
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
  rm -f "$dom" "$server_log"
}
trap cleanup EXIT

ready=""
for _ in {1..50}; do
  if python3 -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:$port/', timeout=0.5)" 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.1
done
if [[ -z "$ready" ]]; then
  echo "本地预览服务启动失败：" >&2
  cat "$server_log" >&2
  exit 1
fi

timeout_cmd=""
if command -v gtimeout >/dev/null 2>&1; then
  timeout_cmd=gtimeout
elif command -v timeout >/dev/null 2>&1; then
  timeout_cmd=timeout
fi

run_with_timeout() {
  RUN_TIMED_OUT=0
  local rc=0
  if [[ -n "$timeout_cmd" ]]; then
    "$timeout_cmd" -k 2 "$shot_timeout" "$@" || rc=$?
    if [[ $rc -eq 124 ]]; then
      RUN_TIMED_OUT=1
    fi
    return "$rc"
  fi

  local flag
  flag="$(mktemp "${TMPDIR:-/tmp}/mio-ui-preview-timeout.XXXXXX")"
  "$@" &
  local pid=$!
  (
    sleep "$shot_timeout"
    echo 1 >"$flag"
    kill -TERM "$pid" 2>/dev/null
    sleep 2
    kill -KILL "$pid" 2>/dev/null
  ) &
  local watcher=$!
  wait "$pid" || rc=$?
  kill "$watcher" 2>/dev/null || true
  wait "$watcher" 2>/dev/null || true
  if [[ -s "$flag" ]]; then
    RUN_TIMED_OUT=1
  fi
  rm -f "$flag"
  return "$rc"
}

# 每张图可覆盖窗口尺寸；默认 1280x900，plans-narrow / indexes-narrow 用 900x900，其余 *-narrow 用 960x768 确认卡片重排。
shot_size() {
  case "$1" in
    indexes-narrow|plans-narrow) printf '900x900' ;;
    *-narrow) printf '960x768' ;;
    *) printf '1280x900' ;;
  esac
}

failed=""
for shot in home home-green-up home-member home-hide-zero home-change import import-done accounts accounts-member accounts-add-empty accounts-add-success accounts-transfer accounts-transfer-done accounts-transfer-list accounts-transfer-undo accounts-recurring accounts-recurring-new accounts-recurring-edit accounts-recurring-skip accounts-recurring-undo accounts-recurring-delete account-edit pending purposes purposes-assign purposes-assign-moved plans plans-index plans-external plans-index-external plans-narrow plans-nobase plans-link plans-savebar plans-saved indexes indexes-green-up indexes-empty indexes-no-history indexes-scrolled indexes-narrow indexes-sort-pe-asc indexes-sort-pe-desc indexes-sort-low-asc indexes-sort-target-desc cash-flows cash-flows-empty cash-flows-detail cash-flows-add cash-flows-add-error cash-flows-member cash-flows-delete cash-flows-import cash-flows-import-done settings settings-backups settings-backups-confirm inbox board board-moved article edit edit-conflict quick-note new-topic content-pending home-content-off settings-content-off loan loan-history topics drafts home-narrow home-change-narrow purposes-narrow purposes-assign-narrow cash-flows-narrow cash-flows-add-narrow pending-narrow import-narrow accounts-narrow accounts-transfer-narrow accounts-recurring-narrow accounts-recurring-new-narrow accounts-recurring-undo-narrow account-edit-narrow settings-narrow settings-backups-confirm-narrow loan-narrow loan-history-narrow board-narrow content-pending-narrow; do
  page="$shot"
  content_off=0
  if [[ "$page" == *-content-off ]]; then
    page="${page%-content-off}"
    content_off=1
  fi
  colors=""
  if [[ "$page" == *-green-up ]]; then
    page="${page%-green-up}"
    colors="green_up"
  fi
  url="http://127.0.0.1:$port/?page=$page"
  if [[ $content_off -eq 1 ]]; then url+="&content=off"; fi
  if [[ -n "$colors" ]]; then url+="&colors=$colors"; fi
  png="$out/$shot.png"
  size="$(shot_size "$shot")"
  budget=15000
  if [[ "$shot" == board-moved || "$shot" == accounts-add-success || "$shot" == accounts-transfer-done || "$shot" == purposes-assign-moved ]]; then budget=2500; fi # 在成功提示收起前截图。
  for attempt in 1 2 3 4 5 6 7 8; do
    rm -f "$png"
    page_rc=0
    run_with_timeout "$chrome" \
      --headless=new \
      --disable-gpu \
      --disable-extensions \
      --hide-scrollbars \
      --no-first-run \
      --no-default-browser-check \
      --window-size="${size/x/,}" \
      --force-device-scale-factor=1 \
      --virtual-time-budget="$budget" \
      --run-all-compositor-stages-before-draw \
      $extra_chrome_flags \
      --dump-dom --screenshot="$png" \
      "$url" >"$dom" || page_rc=$?
    if [[ $RUN_TIMED_OUT -eq 1 ]]; then
      echo "截图超时（${shot_timeout}s）：$shot" >&2
    elif [[ $page_rc -ne 0 ]]; then
      echo "截图失败（退出码 ${page_rc}）：$shot" >&2
    elif ! grep -q "<html [^>]*data-preview-ready=\"$shot\"" "$dom"; then
      echo "截图失败（页面未就绪）：$shot" >&2
    elif [[ ! -s "$png" ]] || (( $(wc -c <"$png") < 16384 )); then
      echo "截图失败（PNG 缺失或疑似空白）：$shot" >&2
    else
      continue 2
    fi
    rm -f "$png"
    echo "第 ${attempt}/3 次截图未通过：$shot" >&2
  done
  failed="$failed $shot"
done

if [[ -n "$failed" ]]; then
  echo "失败页：${failed# }" >&2
  exit 1
fi

printf '截图输出：%s\n' "$out"
