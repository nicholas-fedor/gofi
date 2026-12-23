#!/bin/bash
# Draws the images that chat apps and social networks show beside a link, one for the docs site and
# one for the GitHub repository. They have gofi's name, the logo, and the poster of the demo. The
# repository's image also has its address.
#
# GitHub takes its image only in the browser, under Social preview in the repository's settings.
# Upload it there again after it changes.
#
# Usage: docs/demo/social.sh, from the repository's root. docs/demo/record.sh runs it after a
# recording.
#
# Requires ffmpeg with FreeType and WOFF2 fonts.

set -euo pipefail

readonly FONTS=docs/static/fonts/jetbrains-mono
readonly OUT=.github/assets
# The gofi Dark theme's bg, border, text, text-muted, and accent colors, from design/tokens.json.
readonly BG=0x0e1416 BORDER=0x2a3a40 TEXT=0xe6f3f5 MUTED=0xa9bfc4 ACCENT=0x61e0ee

# Prints the filter that draws one line of text.
#
# Arguments: the font's weight, the text, its size, its color, and its x and y position.
line() {
    echo ",drawtext=fontfile=$FONTS/JetBrainsMono-$1.woff2:text='$2':fontsize=$3:fontcolor=$4:x=$5:y=$6"
}

# Draws one image. The window is centered and runs off the bottom edge.
#
# Arguments: the file's name, its size, the window's width and y position, the logo's width and
# position, and the lines of text.
draw() {
    local file=$1 size=$2 window_width=$3 window_y=$4 logo_width=$5 logo_at=$6
    shift 6

    local lines
    lines=$(printf '%s' "$@")

    ffmpeg -loglevel error -y -f lavfi -i "color=$BG:s=$size" \
        -i docs/static/images/demo.webp -i .github/assets/logo.png \
        -filter_complex "
            [1]scale=$window_width:-1:flags=lanczos,pad=iw+2:ih+2:1:1:${BORDER}[window];
            [2]scale=$logo_width:-1:flags=lanczos[logo];
            [0][window]overlay=(W-w)/2:${window_y}[framed];
            [framed][logo]overlay=$logo_at$lines
        " -frames:v 1 -update 1 "$OUT/$file"
}

draw social.png 1200x630 1080 210 190 920:32 \
    "$(line Bold gofi 84 $TEXT 60 48)" \
    "$(line Regular 'A terminal music player' 34 $MUTED 62 140)"

# At these sizes, the 30 characters of the address are as wide as the 23 of the tagline.
draw social-github.png 1280x640 1152 230 202 981:40 \
    "$(line Bold gofi 84 $TEXT 64 28)" \
    "$(line Regular 'A terminal music player' 39 $MUTED 66 121)" \
    "$(line Regular github.com/nicholas-fedor/gofi 30 $ACCENT 66 176)"
