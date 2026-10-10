#!/usr/bin/env bash
# Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Regenerates the ReplayGain fixtures in this directory: one file for each place a format keeps
# its loudness tags. Requires ffmpeg (with libmp3lame, libvorbis and libopus) and python3.
# Every track is a 0.25 s sine.

set -euo pipefail
cd "$(dirname "$0")"
rm -f -- *.flac *.mp3 *.ogg *.opus *.m4a

# ff encodes the sine at a sample rate without any metadata of its own: ff <rate> <args...>.
ff() {
	ffmpeg -hide_banner -loglevel error -y -fflags +bitexact -flags:a +bitexact -f lavfi \
		-i "sine=frequency=440:sample_rate=$1:duration=0.25" -ac 2 -map_metadata -1 -fflags +bitexact "${@:2}"
}

# The four ReplayGain tags in upper case, as most taggers write them, and in lower case.
upper=(
	-metadata "REPLAYGAIN_TRACK_GAIN=-7.10 dB" -metadata "REPLAYGAIN_TRACK_PEAK=0.988831"
	-metadata "REPLAYGAIN_ALBUM_GAIN=-6.50 dB" -metadata "REPLAYGAIN_ALBUM_PEAK=0.999969"
)
lower=(
	-metadata "replaygain_track_gain=-7.10 dB" -metadata "replaygain_track_peak=0.988831"
	-metadata "replaygain_album_gain=-6.50 dB" -metadata "replaygain_album_peak=0.999969"
)

# A FLAC whose Vorbis comments hold the tags.
ff 44100 -c:a flac -metadata title="Gain" "${upper[@]}" track.flac

# An MP3 whose ID3v2 TXXX frames hold the tags.
ff 44100 -c:a libmp3lame -q:a 6 -id3v2_version 4 -metadata title="Gain" "${upper[@]}" track.mp3

# An Ogg Vorbis file whose comments hold the tags in lower case.
ff 44100 -c:a libvorbis -q:a 0 -metadata title="Gain" "${lower[@]}" track.ogg

# An Opus file with R128 gains in Q7.8 dB relative to -23 LUFS: -1234 is -4.8203125 dB and
# -2560 is -10 dB, which are 0.1796875 dB and -5 dB at the ReplayGain reference of -18 LUFS.
ff 48000 -c:a libopus -metadata title="Gain" -metadata R128_TRACK_GAIN=-1234 \
	-metadata R128_ALBUM_GAIN=-2560 track.opus

# A FLAC without ReplayGain tags.
ff 44100 -c:a flac -metadata title="Plain" plain.flac

# An M4A whose iTunes freeform atoms (----:com.apple.iTunes:replaygain_*) hold the tags in lower
# case, as foobar2000 writes them. ffmpeg writes no freeform atoms, so they are added to the ilst
# atom afterwards. ffmpeg places moov after mdat, so no chunk offset moves.
ff 44100 -c:a aac -b:a 64k -metadata title="Gain" track.m4a
python3 -I - track.m4a <<'PY'
import struct
import sys

path = sys.argv[1]
with open(path, "rb") as f:
    data = bytearray(f.read())


def atom(kind, body):
    return struct.pack(">I", 8 + len(body)) + kind + body


def freeform(name, value):
    mean = atom(b"mean", b"\0\0\0\0" + b"com.apple.iTunes")
    label = atom(b"name", b"\0\0\0\0" + name.encode())
    text = atom(b"data", b"\0\0\0\1" + b"\0\0\0\0" + value.encode())
    return atom(b"----", mean + label + text)


def find(start, end, kind):
    pos = start
    while pos < end:
        (size,) = struct.unpack(">I", data[pos : pos + 4])
        if data[pos + 4 : pos + 8] == kind:
            return pos, size
        pos += size
    sys.exit("no %s atom" % kind.decode())


moov, moov_size = find(0, len(data), b"moov")
if moov + moov_size != len(data):
    sys.exit("moov is not the last atom")
udta, udta_size = find(moov + 8, moov + moov_size, b"udta")
meta, meta_size = find(udta + 8, udta + udta_size, b"meta")
ilst, ilst_size = find(meta + 12, meta + meta_size, b"ilst")

extra = b"".join(
    freeform(name, value)
    for name, value in [
        ("replaygain_track_gain", "-7.10 dB"),
        ("replaygain_track_peak", "0.988831"),
        ("replaygain_album_gain", "-6.50 dB"),
        ("replaygain_album_peak", "0.999969"),
    ]
)

end = ilst + ilst_size
data[end:end] = extra
for pos in (moov, udta, meta, ilst):
    (size,) = struct.unpack(">I", data[pos : pos + 4])
    data[pos : pos + 4] = struct.pack(">I", size + len(extra))

with open(path, "wb") as f:
    f.write(bytes(data))
PY
