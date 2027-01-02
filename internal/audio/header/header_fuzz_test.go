// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/flac-decoder/metadata"

	"github.com/nicholas-fedor/gofi/internal/audio/mp4/mp4test"
)

// seedSize is how much of each audio fixture seeds the corpus, which is the whole header of every
// container except an MP4 file whose movie box follows its audio.
const seedSize = 1 << 10

// checkResult fails the run when a probe broke an invariant every probe keeps, whatever the input:
//   - it reads at most 8 KiB.
//   - every failure of an in-memory read is [ErrUnrecognized] and never an end-of-file error.
//   - a format has a codec and no negative numbers.
//
// Parameters:
//   - t: the fuzz run.
//   - src: the reader the probe read through.
//   - info: the format the probe returned.
//   - err: the probe's error.
func checkResult(t *testing.T, src *countingReader, info Info, err error) {
	t.Helper()

	require.LessOrEqual(t, src.asked, maxRead, "the probe stays within its budget")

	if err != nil {
		require.ErrorIs(t, err, ErrUnrecognized)
		require.NotErrorIs(t, err, io.EOF)
		require.NotErrorIs(t, err, io.ErrUnexpectedEOF)
		assert.Equal(t, Info{}, info, "a failed probe returns no format")

		return
	}

	require.NotEmpty(t, info.Codec)
	require.GreaterOrEqual(t, info.SampleRate, 0)
	require.GreaterOrEqual(t, info.BitDepth, 0)
	require.GreaterOrEqual(t, info.InputRate, 0)
}

// fuzzParser runs one container's parser over data from its first byte and checks the result.
//
// Parameters:
//   - t: the fuzz run.
//   - data: the input.
//   - parse: runs the parser on a source over data.
func fuzzParser(t *testing.T, data []byte, parse func(in *source) (Info, error)) {
	t.Helper()

	src := newCounting(data)
	info, err := parse(&source{src: src, left: maxRead, boxes: maxBoxes})

	checkResult(t, src, info, err)
}

// addFixtures adds the first KiB of each audio fixture to the corpus, from offset skip.
//
// Parameters:
//   - f: the fuzz test.
//   - skip: how many bytes of each fixture to leave out, such as a signature the parser expects to
//     have been read.
//   - names: the fixtures.
func addFixtures(f *testing.F, skip int, names ...string) {
	f.Helper()

	for _, name := range names {
		data := fixture(f, name)
		f.Add(data[skip:min(len(data), seedSize)])
	}
}

// FuzzProbe checks that [Probe] keeps its invariants on any file and that a format it returns is
// plausible.
//
// The corpus has the first KB of every audio fixture and the synthetic WAV, FLAC, Ogg, and MP4
// files of the unit tests, and whole fixtures for AAC in MP4, whose movie box ends the file.
func FuzzProbe(f *testing.F) {
	addFixtures(f, 0, "s16-44k-stereo.flac", "s24-96k-stereo.flac", "s16-44k.wav", "s24-44k.wav",
		"f32-44k.wav", "vbr-art.mp3", "cbr-22k-mono.mp3", "vorbis-44k.ogg", "opus-44k.opus", "flac-44k.oga",
		"not-audio.mp3")
	f.Add(fixture(f, "aac-44k.m4a"))
	f.Add(wavFile(chunk("LIST", []byte("odd")), chunk(fmtChunk, extensibleBody(formatPCM, 96_000, 32, 24))))
	f.Add(flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 192_000, 24))
	f.Add(oggPage(0, opusPacket(1, 44_100)))
	f.Add(m4a(track(mp4test.Box(alacType, sampleEntry(0, 24, 48_000, 0), alacConfig(24, 96_000)))))

	f.Fuzz(func(t *testing.T, data []byte) {
		src := newCounting(data)
		info, err := Probe(t.Context(), src)

		checkResult(t, src, info, err)

		if err == nil {
			assert.True(t, plausible(info), "%+v", info)
		}
	})
}

// FuzzFLAC checks that the FLAC parser keeps the invariants on any stream. The corpus has the start of
// the FLAC fixtures and a synthetic 24-bit 192 kHz file.
func FuzzFLAC(f *testing.F) {
	addFixtures(f, 0, "s16-44k-stereo.flac", "s24-96k-stereo.flac", "s16-48k-5ch1.flac")
	f.Add(flacFile(metadata.TypeStreamInfo, flacStreamInfoSize, 192_000, 24))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzParser(t, data, func(in *source) (Info, error) { return in.flac(0) })
	})
}

// FuzzWAV checks that the WAV parser keeps the invariants on any chunks after the RIFF WAVE header.
// The corpus has the chunks of the integer, WAVE_FORMAT_EXTENSIBLE, and float WAV fixtures, and a
// synthetic file whose fmt chunk follows an odd-sized chunk.
func FuzzWAV(f *testing.F) {
	addFixtures(f, sniffSize, "s16-44k.wav", "s24-44k.wav", "f32-44k.wav")
	f.Add(wavFile(chunk("bext", []byte("x")), chunk(fmtChunk, fmtBody(formatPCM, 48_000, 16)))[sniffSize:])

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzParser(t, data, func(in *source) (Info, error) { return in.wav(0) })
	})
}

// FuzzMP3 checks that the MP3 frame search keeps the invariants on any data. The corpus has the
// MPEG-1 and MPEG-2 fixtures, ID3v2 tags and all, and synthetic frames after junk with a false sync
// word in it.
func FuzzMP3(f *testing.F) {
	addFixtures(f, 0, "vbr-art.mp3", "cbr-22k-mono.mp3")
	f.Add(append([]byte{0, 0xff, 0xfb, 0x10, 0x00}, frames(frameHeader(mpeg1, layer3, 9, 0), 417, 2)...))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzParser(t, data, func(in *source) (Info, error) { return in.mpeg(0) })
	})
}

// FuzzOgg checks that the Ogg parser keeps the invariants on any first page. The corpus has the
// Vorbis and Opus fixtures, and synthetic pages for Opus and for a Vorbis header longer than one
// segment.
func FuzzOgg(f *testing.F) {
	addFixtures(f, 0, "vorbis-44k.ogg", "opus-44k.opus")
	f.Add(oggPage(0, opusPacket(1, 44_100)))
	f.Add(oggPage(0, append(vorbisPacket(0, 32_000), make([]byte, 300)...)))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzParser(t, data, func(in *source) (Info, error) { return in.ogg(0) })
	})
}

// FuzzMP4 checks that the MP4 box walk keeps the invariants on any boxes.
//
// The corpus has the AAC fixture, whose movie box ends the file. It also has synthetic files with
// ALAC in version 0 and 1 sound descriptions, AAC after a cover art track, and a 64-bit box size.
func FuzzMP4(f *testing.F) {
	f.Add(fixture(f, "aac-44k.m4a"))
	f.Add(m4a(track(mp4test.Box(alacType, sampleEntry(0, 24, 48_000, 0), alacConfig(24, 96_000)))))
	f.Add(m4a(track(mp4test.Box(alacType, sampleEntry(1, 16, 44_100, entryV1Extra), alacConfig(16, 44_100)))))
	f.Add(m4a(track(mp4test.Box("jpeg", make([]byte, 40))), track(mp4test.Box(mp4aType, sampleEntry(0, 16, 44_100, 0)))))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzParser(t, data, func(in *source) (Info, error) { return in.mp4(0) })
	})
}
