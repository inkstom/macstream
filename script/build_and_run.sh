#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
app="$PWD/dist/MacStream.app"
binary="$app/Contents/MacOS/MacStream"
mode="${1:-run}"

case "$mode" in
  run|--build-only|--verify|--debug|--logs|--telemetry) ;;
  *) echo "Usage: $0 [--build-only|--verify|--debug|--logs|--telemetry]" >&2; exit 2 ;;
esac

if [[ "$mode" != --build-only ]]; then
  pkill -x MacStream >/dev/null 2>&1 || true
fi
mkdir -p "$(dirname "$binary")"
CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0 go build -o "$binary" ./cmd/macstream
cp MacStream-Info.plist "$app/Contents/Info.plist"
codesign --force --sign - "$app"

case "$mode" in
  run) open -n "$app" ;;
  --build-only) printf '%s\n' "$app" ;;
  --verify) open -n "$app"; sleep 1; pgrep -x MacStream >/dev/null ;;
  --debug) lldb -- "$binary" ;;
  --logs|--telemetry) open -n "$app"; /usr/bin/log stream --info --predicate 'process == "MacStream"' ;;
esac
