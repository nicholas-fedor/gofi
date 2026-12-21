// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package check

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Limits of the fuzz targets of the header checks.
const (
	// maxFuzzInput is the largest input a fuzz target of a header check reads. A larger one only
	// slows the fuzzer down.
	maxFuzzInput = 1 << 17
	// fuzzSeedSize is how much of each audio fixture seeds the corpus.
	fuzzSeedSize = 1 << 14
)

// FuzzCheckWAV feeds arbitrary bytes to the WAV header check, as a file and as a stream.
//
// It checks that a header it passes comes back with every byte of the input from its start. A
// header it refuses fails as a malformed WAV header, or with the end of the input when the input
// stops inside it.
//
// The seed corpus has the first 16 KiB of the WAV fixtures and a synthetic CD audio file with a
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

		checked, err := WAV(src)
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

// FuzzCheckOgg feeds arbitrary bytes to the Ogg header check as a file and as a stream.
//
// A check that passes gives back every byte of the input from its start. A stream it stops gives
// back a prefix of the input and then fails as a malformed Vorbis header.
//
// The seed corpus has the Vorbis fixture, synthetic streams with a good and an empty codebook,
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

		checked, err := Ogg(src)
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
// passes a header or refuses it as a malformed Vorbis header, within a bounded time whatever its
// codebooks declare.
//
// The seed corpus has the setup headers of the unit tests:
//   - good codebooks with and without a lookup table.
//   - a codebook with no entries.
//   - a lookup with no dimensions.
//   - a lookup table with too many values.
//   - ordered runs that stall.
//   - a header cut short.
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

// fixture reads an audio fixture by its file name, and fails the test when it cannot.
//
// Parameters:
//   - tb: the test or fuzz target.
//   - name: the fixture's file name.
//
// Returns:
//   - []byte: the file.
func fixture(tb testing.TB, name string) []byte {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	require.NoError(tb, err)

	return data
}
