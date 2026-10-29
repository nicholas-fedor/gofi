#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the HLS segment fixtures in this directory: one second of a 440 Hz sine in AAC.
# It is written once in MPEG-TS and once as packed ADTS, as HLS stations send their segments.
# Requires ffmpeg.

set -euo pipefail
cd "$(dirname "$0")"

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact "$@"
}

tone="sine=frequency=440:sample_rate=44100:duration=1,volume=0.5,aformat=channel_layouts=stereo"

ff -f lavfi -i "$tone" -map_metadata -1 -flags:a +bitexact -c:a aac -b:a 64k -f mpegts segment-aac.ts
ff -f lavfi -i "$tone" -map_metadata -1 -flags:a +bitexact -c:a aac -b:a 64k -f adts segment-aac.aac
