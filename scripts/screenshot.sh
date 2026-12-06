#!/bin/sh
# Renders docs/today.svg, the README's picture of otclip, from the fake
# server's tasks. Needs Go, freeze and the DejaVu Sans Mono font:
#   go install github.com/charmbracelet/freeze@latest
#   sudo apt install fonts-dejavu-core   (or set FONT to its .ttf file)
# The font is embedded in the picture: it has every symbol otclip draws, so
# the columns line up in any browser.
set -eu
cd "$(dirname "$0")/.."
command -v freeze >/dev/null || { echo "freeze not found: go install github.com/charmbracelet/freeze@latest" >&2; exit 1; }
font=${FONT:-$(fc-match -f '%{file}' 'DejaVu Sans Mono:style=Book' 2>/dev/null || true)}
case $font in
*DejaVuSansMono.ttf) ;;
*) echo "DejaVu Sans Mono not found: install it, or set FONT to DejaVuSansMono.ttf" >&2; exit 1 ;;
esac
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
go run ./internal/fakeserver/screenshot >"$tmp"
freeze "$tmp" --language ansi --window --background "#282A36" \
	--padding 20,24 --border.radius 8 --line-height 1.2 \
	--font.family "DejaVu Sans Mono" --font.file "$font" --font.size 14 \
	--output docs/today.svg </dev/null # freeze reads stdin unless it is a terminal
# freeze lays the columns out 8.33px apart at 14px, but DejaVu Sans Mono's
# glyphs are 0.602em wide (8.43px), so the text would drift right of the
# highlights. Drawn at 13.84px they are exactly one column wide.
sed -i.bak 's/font-size="14.00px"/font-size="13.84px"/' docs/today.svg && rm docs/today.svg.bak
