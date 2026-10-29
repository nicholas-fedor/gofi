// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Limits of the decoder fuzz targets.
const (
	// maxFuzzInput is the largest input a decoder fuzz target reads. A larger one only slows
	// the fuzzer down, since each decoder reads a bounded number of frames.
	maxFuzzInput = 1 << 17
	// fuzzSeedSize is how much of each audio fixture seeds the corpus.
	fuzzSeedSize = 1 << 14
	// fuzzReads is how many reads a decoder fuzz target makes of a decoded stream.
	fuzzReads = 64
	// fuzzFrames is how many frames each read asks for.
	fuzzFrames = 512
)

// errOpenPanicked is the failure of an open whose decoder panicked, as the playback controller
// turns it into the entry's failure.
var errOpenPanicked = errors.New("the open panicked")

// nativeCodecs are the codecs gofi decodes in the process, without ffmpeg.
var nativeCodecs = []media.Codec{media.CodecMP3, media.CodecFLAC, media.CodecOgg, media.CodecWAV}

// decodeFixtures are the audio fixtures that seed the decoder corpus, with their codecs.
var decodeFixtures = map[string]media.Codec{
	"s16-44k-stereo.flac": media.CodecFLAC,
	"s16-44k-mono.flac":   media.CodecFLAC,
	"s16-48k-5ch1.flac":   media.CodecFLAC,
	"s24-96k-stereo.flac": media.CodecFLAC,
	"no-seektable.flac":   media.CodecFLAC,
	"truncated.flac":      media.CodecFLAC,
	"s16-44k.wav":         media.CodecWAV,
	"s24-44k.wav":         media.CodecWAV,
	"f32-44k.wav":         media.CodecWAV,
	"vbr-art.mp3":         media.CodecMP3,
	"cbr-22k-mono.mp3":    media.CodecMP3,
	"not-audio.mp3":       media.CodecMP3,
	"vorbis-44k.ogg":      media.CodecOgg,
}

// FuzzDecode feeds arbitrary bytes to [Decode] for each codec gofi decodes in the process, as a
// local file that seeks and as a stream that does not. It opens the decoder under a recover, as
// the playback controller does, and streams through [Guard], as the engine does. A panic in a
// decoder therefore fails the open or ends the stream. A hang, a panic outside those guards, or a
// decoder that breaks its contract fails the run.
//
// An open that succeeds plays a sample rate from 1 Hz to 768 kHz, at least one channel and a
// length of 0 or more frames. A stream that cannot seek is never seekable. Each read fills
// between 0 and the frames asked for, and a seekable stream seeks to its middle.
//
// The seed corpus holds the first 16 KiB of every WAV, FLAC, MP3 and Vorbis fixture under its own
// codec, as a file and as a stream. It also holds half and a tenth of that start of each fixture.
// The start of each MP3 fixture also goes under the FLAC codec.
func FuzzDecode(f *testing.F) {
	for name, codec := range decodeFixtures {
		data := fixture(f, name)
		head := data[:min(len(data), fuzzSeedSize)]

		f.Add(head, codecIndex(codec), true)
		f.Add(head, codecIndex(codec), false)
		f.Add(head[:len(head)/2], codecIndex(codec), true)
		f.Add(head[:len(head)/10], codecIndex(codec), false)

		if codec == media.CodecMP3 {
			f.Add(head, codecIndex(media.CodecFLAC), true)
		}
	}

	f.Fuzz(func(t *testing.T, data []byte, pick uint8, seekable bool) {
		if len(data) > maxFuzzInput {
			return
		}

		codec := nativeCodecs[int(pick)%len(nativeCodecs)]

		var src io.ReadCloser = streamBody{Reader: bytes.NewReader(data)}
		if seekable {
			src = fileBody{Reader: bytes.NewReader(data)}
		}

		dec, err := openRecovered(t.Context(), src, codec)
		if err != nil {
			if dec != nil {
				t.Fatalf("a failed %s open returned a decoder: %v", codec, err)
			}

			return
		}

		defer func() { _ = dec.Stream.Close() }()

		checkDecoded(t, dec, codec, seekable)
		playDecoded(t, dec)
	})
}

// FuzzCheckWAV feeds arbitrary bytes to the WAV header check, as a file and as a stream. It
// checks that a header it passes comes back with every byte of the input from its start. A
// header it refuses fails as a malformed WAV header, or with an early end when the input stops
// inside it.
//
// The seed corpus holds the first 16 KiB of the WAV fixtures and a synthetic CD audio file with a
// tag chunk before its samples.
func FuzzCheckWAV(f *testing.F) {
	for _, name := range []string{"s16-44k.wav", "s24-44k.wav", "f32-44k.wav"} {
		data := fixture(f, name)
		f.Add(data[:min(len(data), fuzzSeedSize)], true)
		f.Add(data[:min(len(data), fuzzSeedSize)], false)
	}

	file := wavFile(wavChunk("LIST", 4, []byte("INFO")), fmtChunk(stereo16), wavChunk("data", 8, make([]byte, 8)))
	f.Add(file, true)
	f.Add(file, false)

	f.Fuzz(func(t *testing.T, data []byte, seekable bool) {
		if len(data) > maxFuzzInput {
			return
		}

		var src io.ReadCloser = streamBody{Reader: bytes.NewReader(data)}
		if seekable {
			src = fileBody{Reader: bytes.NewReader(data)}
		}

		checked, err := checkWAV(src)
		if err != nil {
			ended := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
			if !errors.Is(err, errBadWAV) && !ended {
				t.Fatalf("refused the header without errBadWAV or an early end: %v", err)
			}

			return
		}

		got, err := io.ReadAll(checked)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("passed the header but gave back %d of %d bytes: %v", len(got), len(data), err)
		}
	})
}

// FuzzCheckOgg feeds arbitrary bytes to the Ogg header check as a file and as a stream. A check
// that passes gives back every byte of the input from its start. A stream it stops gives back a
// prefix of the input and then fails as a malformed Vorbis header.
//
// The seed corpus holds the Vorbis fixture, synthetic streams with a good and an empty codebook,
// and the two chained.
func FuzzCheckOgg(f *testing.F) {
	data := fixture(f, "vorbis-44k.ogg")
	good := vorbisStream(1, setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 0))
	bad := vorbisStream(2, setupPacket(codebook{dimensions: 1, entries: 0, lookup: 0, ordered: false, stalls: false}, 0))

	for _, seed := range [][]byte{data, good, bad, append(append([]byte{}, good...), bad...)} {
		f.Add(seed, true)
		f.Add(seed, false)
	}

	f.Fuzz(func(t *testing.T, data []byte, seekable bool) {
		if len(data) > maxFuzzInput {
			return
		}

		var src io.ReadCloser = streamBody{Reader: bytes.NewReader(data)}
		if seekable {
			src = fileBody{Reader: bytes.NewReader(data)}
		}

		checked, err := checkOgg(src)
		if err != nil {
			if !errors.Is(err, errBadOgg) {
				t.Fatalf("refused the file without errBadOgg: %v", err)
			}

			return
		}

		got, err := io.ReadAll(checked)
		if !bytes.HasPrefix(data, got) {
			t.Fatalf("gave back %d bytes that the input does not start with", len(got))
		}

		if err == nil && len(got) != len(data) {
			t.Fatalf("gave back %d of %d bytes", len(got), len(data))
		}

		if err != nil && !errors.Is(err, errBadOgg) {
			t.Fatalf("stopped the stream without errBadOgg: %v", err)
		}
	})
}

// FuzzCheckVorbisSetup feeds arbitrary setup headers to the codebook check and checks that it
// passes a header or refuses it as a malformed Vorbis header, within a bounded time whatever
// its codebooks declare.
//
// The seed corpus holds the setup headers of the unit tests: good codebooks with and without a
// lookup table, and codebooks with no entries, no dimensions, too many values, runs that stall
// and a header cut short.
func FuzzCheckVorbisSetup(f *testing.F) {
	for _, seed := range [][]byte{
		setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 0),
		setupPacket(codebook{dimensions: 1, entries: 8, lookup: 0, ordered: true, stalls: false}, 0),
		setupPacket(codebook{dimensions: 1, entries: 0, lookup: 0, ordered: false, stalls: false}, 0),
		setupPacket(codebook{dimensions: 0, entries: 4, lookup: 2, ordered: false, stalls: false}, 0),
		setupPacket(codebook{dimensions: 65535, entries: 1 << 9, lookup: 1, ordered: true, stalls: false}, 0),
		setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 2),
		setupPacket(codebook{dimensions: 1, entries: 1 << 20, lookup: 0, ordered: true, stalls: true}, 0),
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, packet []byte) {
		if len(packet) > maxFuzzInput {
			return
		}

		err := checkVorbisSetup(packet)
		if err != nil && !errors.Is(err, errBadOgg) {
			t.Fatalf("refused the header without errBadOgg: %v", err)
		}
	})
}

// codecIndex returns where a codec sits among the codecs gofi decodes without ffmpeg, as a fuzz
// input picks it: MP3, FLAC, Ogg and WAV, in that order.
//
// Parameters:
//   - codec: the codec.
//
// Returns:
//   - uint8: its index.
func codecIndex(codec media.Codec) uint8 {
	for i, native := range nativeCodecs {
		if native == codec {
			return uint8(i)
		}
	}

	return 0
}

// openRecovered opens a decoder as the playback controller does, turning a panic of the open
// into its failure.
//
// Parameters:
//   - ctx: checked before any data is read.
//   - src: the encoded audio.
//   - codec: its codec.
//
// Returns:
//   - *Decoded: the decoder, or nil on failure.
//   - error: the open failure, or a failure that names the panic when the open panicked.
func openRecovered(ctx context.Context, src io.ReadCloser, codec media.Codec) (dec *Decoded, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			_ = src.Close()
			dec, err = nil, fmt.Errorf("%w: %v", errOpenPanicked, cause)
		}
	}()

	return Decode(ctx, src, codec)
}

// checkDecoded fails the run for a decoder whose format or length breaks the contract of
// [Decode].
//
// Parameters:
//   - t: the fuzz run.
//   - dec: the decoder.
//   - codec: the codec it was opened with.
//   - seekable: whether its source seeks.
func checkDecoded(t *testing.T, dec *Decoded, codec media.Codec, seekable bool) {
	t.Helper()

	switch {
	case dec.Stream == nil:
		t.Fatalf("a %s open returned no stream", codec)
	case !playsRate(int(dec.Format.SampleRate)):
		t.Fatalf("a %s open passed a sample rate of %d Hz", codec, dec.Format.SampleRate)
	case dec.Format.NumChannels <= 0:
		t.Fatalf("a %s open passed %d Channels", codec, dec.Format.NumChannels)
	case dec.Frames < 0:
		t.Fatalf("a %s open passed a length of %d frames", codec, dec.Frames)
	case dec.Seekable && !seekable:
		t.Fatalf("a %s stream that cannot seek is seekable", codec)
	default:
	}
}

// playDecoded streams up to 64 reads of 512 frames from a decoder through the engine's guard.
// Then it seeks a seekable decoder to its middle and reads once more.
//
// Parameters:
//   - t: the fuzz run.
//   - dec: the decoder.
func playDecoded(t *testing.T, dec *Decoded) {
	t.Helper()

	stream := Guard(dec.Stream)
	buf := make([][2]float64, fuzzFrames)

	for range fuzzReads {
		filled, ok := stream.Stream(buf)
		if filled < 0 || filled > len(buf) {
			t.Fatalf("a read filled %d of %d frames", filled, len(buf))
		}

		if !ok {
			break
		}
	}

	_ = stream.Err()

	if !dec.Seekable || stream.err != nil {
		return
	}

	if SeekGuarded(dec.Stream, dec.Frames/2) != nil {
		return
	}

	filled, _ := stream.Stream(buf)
	if filled < 0 || filled > len(buf) {
		t.Fatalf("a read after a seek filled %d of %d frames", filled, len(buf))
	}

	_ = stream.Err()
}
