#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the audio decode fixtures in this directory.
# Requires ffmpeg (with libmp3lame and libvorbis), flac and metaflac.
# Every fixture is a 0.5 s 440 Hz sine unless noted.

set -euo pipefail
cd "$(dirname "$0")"

ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact "$@"
}

tone() {
	local rate=$1 channels=$2
	echo "sine=frequency=440:sample_rate=${rate}:duration=0.5,volume=0.5,aformat=channel_layouts=${channels}"
}

# The reference encoder writes a SEEKTABLE, which ffmpeg does not.
ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a pcm_s16le s16-44k.wav
flac --totally-silent --force --no-padding -o s16-44k-stereo.flac s16-44k.wav
ff -f lavfi -i "$(tone 44100 mono)" -map_metadata -1 -flags:a +bitexact \
	-c:a flac -sample_fmt s16 s16-44k-mono.flac
ff -f lavfi -i "$(tone 96000 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a flac -sample_fmt s32 -bits_per_raw_sample 24 s24-96k-stereo.flac
# The tone is in every channel, so the front pair is audible.
ff -f lavfi -i "$(tone 48000 mono),pan=5.1|c0=c0|c1=c0|c2=c0|c3=c0|c4=c0|c5=c0" \
	-map_metadata -1 -flags:a +bitexact -c:a flac -sample_fmt s16 s16-48k-5ch1.flac

# 3 s of tagged silence at 176.4 kHz, a rate whose every frame makes the FLAC decoder print a
# warning with the standard logger.
ff -f lavfi -i "anullsrc=r=176400:cl=stereo" -t 3 -map_metadata -1 -flags:a +bitexact \
	-metadata title=Down -metadata artist=311 -metadata album=311 -metadata date=1995 \
	-metadata track=1 -c:a flac -sample_fmt s16 s16-176k-silence.flac

# The same stereo FLAC with its SEEKTABLE block removed.
cp s16-44k-stereo.flac no-seektable.flac
metaflac --remove --block-type=SEEKTABLE no-seektable.flac

# VBR MP3 with an embedded 8x8 cover image.
ff -f lavfi -i "color=c=0x61E0EE:s=8x8" -frames:v 1 cover.png
ff -f lavfi -i "$(tone 44100 stereo)" -i cover.png -map 0:a -map 1:v \
	-map_metadata -1 -flags:a +bitexact -c:a libmp3lame -q:a 4 -c:v copy \
	-id3v2_version 3 -metadata:s:v comment="Cover (front)" vbr-art.mp3
rm cover.png

ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a libvorbis -q:a 2 vorbis-44k.ogg
ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a pcm_s24le s24-44k.wav
# AAC in an M4A file, which only ffmpeg decodes.
ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a aac -b:a 64k aac-44k.m4a
ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a pcm_f32le f32-44k.wav
# 24-bit 96 kHz ALAC, whose rate only the ALAC configuration box can hold.
ff -f lavfi -i "$(tone 96000 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a alac -sample_fmt s32p alac-s24-96k.m4a
# Opus in Ogg, which decodes to 48 kHz whatever its input rate.
ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a libopus -b:a 32k opus-44k.opus
# MPEG-2 layer III, whose sample rates are half the MPEG-1 ones.
ff -f lavfi -i "$(tone 22050 mono)" -map_metadata -1 -flags:a +bitexact \
	-c:a libmp3lame -b:a 32k cbr-22k-mono.mp3
# MPEG-1 Layer II, which ffmpeg's own encoder writes without a tag.
ff -f lavfi -i "$(tone 44100 stereo)" -map_metadata -1 -flags:a +bitexact \
	-c:a mp2 -b:a 192k mp2-44k.mp2

# A FLAC truncated inside its first audio frame, and a file that is not audio at all.
head -c 200 s16-44k-stereo.flac >truncated.flac
printf 'this is not an audio file\n' >not-audio.mp3
