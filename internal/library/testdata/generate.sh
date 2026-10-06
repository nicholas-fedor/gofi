#!/usr/bin/env bash
# Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the tagged library fixtures under music/. Requires ffmpeg.
# Every track is a 0.25 s sine, so durations are 250 ms.

set -euo pipefail
cd "$(dirname "$0")"
rm -rf music
mkdir -p "music/Massive Attack/Mezzanine" "music/Björk/Homogenic" "music/Loose" "music/.hidden"

tone() {
	echo "sine=frequency=440:sample_rate=44100:duration=0.25"
}

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact -flags:a +bitexact -f lavfi \
		-i "$(tone)" -ac 2 "$@"
}

ff -c:a flac \
	-metadata title="Angel" -metadata artist="Massive Attack" -metadata album="Mezzanine" \
	-metadata album_artist="Massive Attack" -metadata track="1/11" -metadata disc="1/1" \
	-metadata date="1998" -metadata genre="Trip Hop" \
	"music/Massive Attack/Mezzanine/01 Angel.flac"

ff -c:a libmp3lame -q:a 6 -id3v2_version 4 \
	-metadata title="Teardrop" -metadata artist="Massive Attack" -metadata album="Mezzanine" \
	-metadata album_artist="Massive Attack" -metadata track="3/11" -metadata disc="1/1" \
	-metadata date="1998" -metadata genre="Trip Hop" \
	"music/Massive Attack/Mezzanine/03 Teardrop.mp3"

ff -c:a libvorbis -q:a 0 \
	-metadata title="Jóga" -metadata artist="Björk" -metadata album="Homogenic" \
	-metadata album_artist="Björk" -metadata track="2" -metadata date="1997" \
	-metadata genre="Electronic" \
	"music/Björk/Homogenic/02 Jóga.ogg"

# A WAV without tags falls back to its file name.
ff -c:a pcm_s16le -map_metadata -1 "music/Loose/untagged demo.wav"

# Files the scanner must skip or report.
printf 'not audio\n' >"music/Loose/notes.txt"
printf 'not really a flac\n' >"music/Loose/broken.flac"
ff -c:a flac -map_metadata -1 "music/.hidden/secret.flac"
