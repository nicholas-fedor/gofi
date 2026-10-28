#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the WebM and MP4 fixtures of the seek package, laid out as YouTube's audio formats are.
# Requires ffmpeg with libopus. Every fixture is a quiet 440 Hz sine in mono at a low bitrate.
#
# - dash.webm: Opus in WebM, 45 s, with its Cues ahead of its Clusters, as YouTube's format 251.
# - dash.m4a: AAC in fragmented MP4, 45 s, with one sidx ahead of its fragments, as format 140.
# - cues-end.webm: Opus in WebM, 20 s, with its Cues after its Clusters, as a file made for
#   download is.

set -euo pipefail
cd "$(dirname "$0")"

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact "$@"
}

tone() {
	echo "sine=frequency=440:sample_rate=48000:duration=$1,volume=0.3"
}

ff -f lavfi -i "$(tone 45)" -map_metadata -1 -ac 1 -c:a libopus -b:a 12k \
	-dash 1 -cues_to_front 1 -cluster_time_limit 5000 -f webm dash.webm
ff -f lavfi -i "$(tone 45)" -map_metadata -1 -ac 1 -c:a aac -b:a 16k \
	-movflags +dash+global_sidx -frag_duration 5000000 -f mp4 dash.m4a
ff -f lavfi -i "$(tone 20)" -map_metadata -1 -ac 1 -c:a libopus -b:a 12k \
	-cluster_time_limit 5000 -f webm cues-end.webm
