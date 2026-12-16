#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the sort tag fixtures in this directory: one file for each place a format keeps its
# sort tags. Requires ffmpeg with libmp3lame. Every track is a 0.25 s sine.

set -euo pipefail
cd "$(dirname "$0")"
rm -f -- *.flac *.mp3

# ff encodes the sine without any metadata of its own: ff <args...>.
ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact -flags:a +bitexact -f lavfi \
		-i "sine=frequency=440:sample_rate=44100:duration=0.25" -ac 2 -map_metadata -1 -fflags +bitexact "$@"
}

# The names, which sort without their leading article unless a sort tag says otherwise.
names=(-metadata "title=The Long Day" -metadata "artist=The Band" -metadata "album=A Night Out"
	-metadata "album_artist=The Band")

# A FLAC whose Vorbis comments hold the four sort tags.
ff -c:a flac "${names[@]}" -metadata "TITLESORT=Long Day" -metadata "ARTISTSORT=Band, The" \
	-metadata "ALBUMSORT=Night Out" -metadata "ALBUMARTISTSORT=Band, The" tagged.flac

# An MP3 whose ID3v2.4 TSOT, TSOP and TSOA frames hold three sort tags, and no album artist sort.
ff -c:a libmp3lame -q:a 6 -id3v2_version 4 "${names[@]}" -metadata "title-sort=Long Day" \
	-metadata "artist-sort=Band, The" -metadata "album-sort=Night Out" tagged.mp3

# A FLAC without sort tags.
ff -c:a flac "${names[@]}" plain.flac
