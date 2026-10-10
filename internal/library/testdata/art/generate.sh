#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the cover art fixtures in this directory: one album folder for each place the
# local files keep a cover. Requires ffmpeg (with libmp3lame) and metaflac.
# Every track is a 0.25 s sine, and every cover an 8x8 solid color.

set -euo pipefail
cd "$(dirname "$0")"
rm -rf Embedded Folder None
mkdir -p Embedded Folder None

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact "$@"
}

tone() {
	echo "sine=frequency=440:sample_rate=44100:duration=0.25"
}

# cover writes an 8x8 image in one color: cover <color> <file>.
cover() {
	ff -f lavfi -i "color=c=$1:s=8x8" -frames:v 1 -update 1 "$2"
}

# flac writes a FLAC without tags or pictures: flac <file>.
flac() {
	ff -f lavfi -i "$(tone)" -ac 2 -map_metadata -1 -flags:a +bitexact -c:a flac "$1"
}

# A FLAC whose PICTURE block holds a PNG front cover.
cover 0x61E0EE front.png
flac "Embedded/01 Picture.flac"
metaflac --import-picture-from=front.png "Embedded/01 Picture.flac"

# An MP3 whose ID3v2 APIC frame holds a JPEG front cover.
cover 0xD6C295 front.jpg
ff -f lavfi -i "$(tone)" -i front.jpg -map 0:a -map 1:v -ac 2 -map_metadata -1 -flags:a +bitexact \
	-c:a libmp3lame -q:a 6 -c:v copy -id3v2_version 3 -metadata:s:v comment="Cover (front)" \
	"Embedded/02 Picture.mp3"
rm front.png front.jpg

# A FLAC without a picture, beside a cover image whose name is in upper case.
flac "Folder/01 Plain.flac"
cover 0x4FCBE0 "Folder/Front.JPG"

# A FLAC without a picture in a folder without a cover image.
flac "None/01 Plain.flac"
