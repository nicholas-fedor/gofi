// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package check

// The bodies the integration tests open.
type (
	// FileBody is a file's body, which can seek, as a local file can.
	FileBody = fileBody
	// StreamBody is a stream's body, which cannot seek, as a station's connection cannot.
	StreamBody = streamBody
)

// The refusals the integration tests expect from the decoder.
var (
	// ErrBadOgg is wrapped by the failure of an Ogg stream whose Vorbis headers the decoder
	// would read unsafely.
	ErrBadOgg = errBadOgg
	// ErrBadWAV is wrapped by the failure of a WAV file whose header the decoder would read
	// unsafely.
	ErrBadWAV = errBadWAV
)

// EmptyCodebookVorbis returns the header pages of a Vorbis stream whose setup header declares a
// codebook with no entries.
//
// Returns:
//   - []byte: the pages.
func EmptyCodebookVorbis() []byte {
	return vorbisStream(1, setupPacket(codebook{dimensions: 1, entries: 0, lookup: 0, ordered: false, stalls: false}, 0))
}

// ZeroBlockWAV returns a CD audio WAV file whose fmt chunk declares a block of 0 bytes.
//
// Returns:
//   - []byte: the file.
func ZeroBlockWAV() []byte {
	return wavFile(fmtChunk(wavFormat{channels: 2, rate: 44_100, block: 0, bits: 16}), wavChunk("data", 4, make([]byte, 4)))
}
