#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the audio the fake SoundCloud serves, laid out as SoundCloud's transcodings are.
# Requires ffmpeg with libmp3lame. Every fixture is a quiet 440 Hz sine in mono, 4 s long.
#
# - track.mp3: MP3 at 128 kbit/s, as the preview_mp3_128_url preview serves it.
# - init.mp4, aac-0.m4s, aac-1.m4s and aac.m3u8: AAC in fragmented MP4 with 2 s segments, as
#   hls_aac_160_url's playlist serves it. Its bitrate is lower to keep the fixture small.

set -euo pipefail
cd "$(dirname "$0")"

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact "$@"
}

tone="sine=frequency=440:sample_rate=44100:duration=4,volume=0.3"

ff -f lavfi -i "$tone" -map_metadata -1 -ac 1 -c:a libmp3lame -b:a 128k -write_xing 0 -id3v2_version 0 track.mp3
ff -f lavfi -i "$tone" -map_metadata -1 -ac 1 -c:a aac -b:a 32k -f hls -hls_time 2 -hls_playlist_type vod \
	-hls_segment_type fmp4 -hls_fmp4_init_filename init.mp4 -hls_segment_filename aac-%d.m4s aac.m3u8
