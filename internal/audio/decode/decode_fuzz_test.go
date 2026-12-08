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

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode/check"
)

// Limits of the decoder fuzz targets.
const (
	// maxFuzzInput is the largest input a decoder's fuzz target reads. A larger one only slows
	// the fuzzer down, since each decoder reads a bounded number of frames.
	maxFuzzInput = 1 << 17
	// fuzzSeedSize is how much of each audio fixture seeds the corpus.
	fuzzSeedSize = 1 << 14
	// fuzzReads is how many reads a decoder fuzz target makes of a decoded stream.
	fuzzReads = 64
	// fuzzFrames is the size of each read, in frames.
	fuzzFrames = 512
)

// errOpenPanicked is the failure of an open whose decoder panicked, as the playback controller
// turns it into the entry's failure.
var errOpenPanicked = errors.New("the open panicked")

// nativeCodecs are the codecs gofi decodes in the process, without ffmpeg.
var nativeCodecs = []audio.Codec{audio.CodecMP3, audio.CodecFLAC, audio.CodecOgg, audio.CodecWAV}

// decodeFixtures are the audio fixtures that seed the decoder corpus, with their codecs.
var decodeFixtures = map[string]audio.Codec{
	"s16-44k-stereo.flac": audio.CodecFLAC,
	"s16-44k-mono.flac":   audio.CodecFLAC,
	"s16-48k-5ch1.flac":   audio.CodecFLAC,
	"s24-96k-stereo.flac": audio.CodecFLAC,
	"no-seektable.flac":   audio.CodecFLAC,
	"truncated.flac":      audio.CodecFLAC,
	"s16-44k.wav":         audio.CodecWAV,
	"s24-44k.wav":         audio.CodecWAV,
	"f32-44k.wav":         audio.CodecWAV,
	"vbr-art.mp3":         audio.CodecMP3,
	"cbr-22k-mono.mp3":    audio.CodecMP3,
	"not-audio.mp3":       audio.CodecMP3,
	"mp2-44k.mp2":         audio.CodecMP2,
	"vorbis-44k.ogg":      audio.CodecOgg,
}

// FuzzDecode feeds arbitrary bytes to [Decode] for each codec gofi decodes in the process, as a
// local file that seeks and as a stream that does not. It opens the decoder under a recover, as
// the playback controller does, and streams through [Guard], as the engine does. Under those
// guards, a panic in a decoder fails the open or ends the stream. A hang, a panic outside those
// guards, or a decoder that breaks its contract fails the run.
//
// An open that succeeds plays a sample rate from 1 Hz to 768 kHz, at least one channel and a
// length of 0 or more frames. A stream that cannot seek is never seekable. Each read fills
// between 0 and the frames asked for, and a seekable stream seeks to its middle.
//
// The seed corpus has the first 16 KiB of each WAV, FLAC, MP3 and Vorbis fixture under its own
// codec, as a file and as a stream. It also has half and a tenth of that start of each fixture.
// The start of each MP3 fixture also goes under the FLAC codec.
func FuzzDecode(f *testing.F) {
	for name, codec := range decodeFixtures {
		data := fixture(f, name)
		head := data[:min(len(data), fuzzSeedSize)]

		f.Add(head, codecIndex(codec), true)
		f.Add(head, codecIndex(codec), false)
		f.Add(head[:len(head)/2], codecIndex(codec), true)
		f.Add(head[:len(head)/10], codecIndex(codec), false)

		if codec == audio.CodecMP3 {
			f.Add(head, codecIndex(audio.CodecFLAC), true)
		}
	}

	f.Fuzz(func(t *testing.T, data []byte, pick uint8, seekable bool) {
		if len(data) > maxFuzzInput {
			return
		}

		codec := nativeCodecs[int(pick)%len(nativeCodecs)]

		var src io.ReadCloser = streamOnly{Reader: bytes.NewReader(data)}
		if seekable {
			src = &trackingCloser{Reader: bytes.NewReader(data), closed: 0}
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

// codecIndex returns the position of a codec in the list of codecs gofi decodes without ffmpeg,
// which is the number a fuzz input picks the codec by. The list is MP3, FLAC, Ogg and WAV, in
// that order.
//
// Parameters:
//   - codec: the codec.
//
// Returns:
//   - uint8: its index.
func codecIndex(codec audio.Codec) uint8 {
	for i, native := range nativeCodecs {
		if native == codec {
			return uint8(i)
		}
	}

	return 0
}

// openRecovered opens a decoder as the playback controller does, under a recover that turns a
// panic of the open into its failure.
//
// Parameters:
//   - ctx: checked before any data is read.
//   - src: the encoded audio.
//   - codec: its codec.
//
// Returns:
//   - *Decoded: the decoder, or nil on failure.
//   - error: the open failure, or a failure with the panic's value when the open panicked.
func openRecovered(ctx context.Context, src io.ReadCloser, codec audio.Codec) (dec *Decoded, err error) {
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
func checkDecoded(t *testing.T, dec *Decoded, codec audio.Codec, seekable bool) {
	t.Helper()

	switch {
	case dec.Stream == nil:
		t.Fatalf("a %s open returned no stream", codec)
	case !check.PlaysRate(int(dec.Format.SampleRate)):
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
