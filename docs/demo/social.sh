#!/bin/bash
# Draws the image that chat apps and social networks show beside a link to the docs site. It has
# gofi's name, the logo, and the poster of the demo.
#
# Usage: docs/demo/social.sh, from the repository's root. docs/demo/record.sh runs it after a
# recording.
#
# Requires ffmpeg with FreeType and WOFF2 fonts.

set -euo pipefail

readonly FONTS=docs/static/fonts/jetbrains-mono
readonly OUT=.github/assets/social.png
# The gofi Dark theme's bg, border, text, and text-muted colors, from design/tokens.json.
readonly BG=0x0e1416 BORDER=0x2a3a40 TEXT=0xe6f3f5 MUTED=0xa9bfc4

ffmpeg -loglevel error -y -f lavfi -i "color=$BG:s=1200x630" \
    -i docs/static/images/demo.webp -i .github/assets/logo.png \
    -filter_complex "
        [1]scale=1080:-1:flags=lanczos,pad=iw+2:ih+2:1:1:${BORDER}[window];
        [2]scale=190:-1:flags=lanczos[logo];
        [0][window]overlay=(W-w)/2:210[framed];
        [framed][logo]overlay=920:32,
        drawtext=fontfile=$FONTS/JetBrainsMono-Bold.woff2:text=gofi:fontsize=84:fontcolor=$TEXT:x=60:y=48,
        drawtext=fontfile=$FONTS/JetBrainsMono-Regular.woff2:text='A terminal music player':fontsize=34:fontcolor=$MUTED:x=62:y=140
    " -frames:v 1 -update 1 "$OUT"
