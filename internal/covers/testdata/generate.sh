#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the cover image fixtures in this directory. Requires ffmpeg (with libwebp).
#
# cover.png is larger than the cache keeps, so it is scaled down, and the others are smaller,
# so they are kept at their size.

set -euo pipefail
cd "$(dirname "$0")"

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact -flags +bitexact "$@"
}

# An 800x600 gradient PNG, wider than tall.
ff -f lavfi -i "gradients=s=800x600:c0=0x61E0EE:c1=0xD6C295:x0=0:y0=0:x1=799:y1=599:nb_colors=2:seed=1" \
	-frames:v 1 -update 1 cover.png

# A 64x48 test pattern JPEG.
ff -f lavfi -i "testsrc2=s=64x48" -frames:v 1 -update 1 -q:v 4 cover.jpg

# A 16x16 lossless WebP in one color.
ff -f lavfi -i "color=c=0x4FCBE0:s=16x16" -frames:v 1 -update 1 -c:v libwebp -lossless 1 cover.webp
