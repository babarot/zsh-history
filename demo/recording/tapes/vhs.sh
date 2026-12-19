#!/usr/bin/env bash
# Record the tapes in this directory with VHS in Docker, then make each MP4 a
# GIF with ffmpeg. The GIF is made apart because VHS's own GIF output is
# unreliable when several containers run at once on macOS.
#
# Each tape is recorded twice: as it is, on Tokyo Night, and as NAME-light,
# on Tokyo Night Day, for the README in a light color scheme. zhist takes
# the light theme there by itself, from the terminal's background. The
# light tape is made from the tape here, so that the two never drift apart.
#
# Usage: vhs.sh [NAME ...]
#   NAME  a tape to record, without .tape; all of them when none
set -euo pipefail

dir="$(cd "$(dirname "$0")" && pwd)"
image="zhist-vhs:local"

tapes=()
for name in "$@"; do
  if [[ ! -f "$dir/$name.tape" ]]; then
    echo "no tape named $name (looked for $dir/$name.tape)" >&2
    exit 2
  fi
  tapes+=("$dir/$name.tape")
done
if [[ ${#tapes[@]} -eq 0 ]]; then
  tapes=("$dir"/*.tape)
fi

# Tokyo Night Day, as VHS takes a theme
light='Set Theme { "name": "tokyonight-day", "black": "#e9e9ed", "red": "#f52a65", "green": "#587539", "yellow": "#8c6c3e", "blue": "#2e7de9", "magenta": "#9854f1", "cyan": "#007197", "white": "#6172b0", "brightBlack": "#a1a6c5", "brightRed": "#f52a65", "brightGreen": "#587539", "brightYellow": "#8c6c3e", "brightBlue": "#2e7de9", "brightMagenta": "#9854f1", "brightCyan": "#007197", "brightWhite": "#3760bf", "background": "#e1e2e7", "foreground": "#3760bf", "selection": "#b7c1e3", "cursor": "#3760bf" }'
rm -rf "$dir/.light"
mkdir "$dir/.light"
trap 'rm -rf "$dir/.light"' EXIT
runs=()
for tape in "${tapes[@]}"; do
  name="$(basename "$tape" .tape)"
  runs+=("$name.tape")
  # Its theme and its output, each on a line of its own
  if [[ $(grep -c -e '^Set Theme ' -e "^Output $name\.mp4\$" "$tape") != 2 ]]; then
    echo "$name.tape: no Set Theme line or no Output $name.mp4 line to make the light tape from" >&2
    exit 2
  fi
  sed -e "s|^Set Theme .*|$light|" -e "s|^Output $name\.mp4\$|Output $name-light.mp4|" "$tape" > "$dir/.light/$name-light.tape"
  runs+=(".light/$name-light.tape")
done

echo "Building $image ..."
docker build -q -t "$image" "$dir" > /dev/null

echo "Recording ${#runs[@]} tape(s) ..."
pids=()
names=()
for run in "${runs[@]}"; do
  name="$(basename "$run" .tape)"
  names+=("$name")
  echo "  > $name"
  docker run --rm --memory=2g --cpus=2 -v "$dir":/data -w /data "$image" "$run" > /dev/null &
  pids+=($!)
done
failures=0
for i in "${!pids[@]}"; do
  if wait "${pids[$i]}"; then
    echo "  ok ${names[$i]}"
  else
    echo "  failed ${names[$i]}" >&2
    failures=$((failures + 1))
  fi
done
if [[ $failures -gt 0 ]]; then
  exit 1
fi

# The VHS image has ffmpeg, so no other image is pulled. The GIF keeps the
# tape's width: scaling it to another blurs the text
echo "Converting MP4 to GIF ..."
for name in "${names[@]}"; do
  docker run --rm -v "$dir":/data -w /data --entrypoint ffmpeg "$image" -y -loglevel error -i "$name.mp4" \
    -vf "fps=12,split[s0][s1];[s0]palettegen=max_colors=256[p];[s1][p]paletteuse=dither=sierra2_4a" \
    "$name.gif"
  echo "  ok $name.gif"
done
