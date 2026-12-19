#!/usr/bin/env bash
# Build zhist and the recording's home for Linux, record the tapes with
# vhs.sh beside them, and copy the GIFs, NAME.gif and NAME-light.gif, next
# to the README's images in docs.
#
# Usage: record.sh [NAME ...]
set -euo pipefail

root="$(cd "$(dirname "$0")/../../.." && pwd)"
dir="$root/demo/recording/tapes"

if ! docker info > /dev/null 2>&1; then
  echo "Docker is not running; start it and try again." >&2
  exit 1
fi

arch="$(docker version --format '{{.Server.Arch}}')"
echo "Building zhist and the home for linux/$arch ..."
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$dir/.bin/zhist" "$root/cmd/zhist"
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$dir/.bin/home" "$root/demo/recording"
trap 'rm -rf "$dir/.bin"' EXIT

"$dir/vhs.sh" "$@"

names=("$@")
if [[ ${#names[@]} -eq 0 ]]; then
  for tape in "$dir"/*.tape; do
    names+=("$(basename "$tape" .tape)")
  done
fi
mkdir -p "$root/docs"
for name in "${names[@]}"; do
  for gif in "$name.gif" "$name-light.gif"; do
    cp "$dir/$gif" "$root/docs/$gif"
    echo "docs/$gif"
  done
done
