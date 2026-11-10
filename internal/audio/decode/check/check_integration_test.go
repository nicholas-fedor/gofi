// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package check_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/decode/check"
)

// TestDecodeMalformedVorbis covers a Vorbis stream with an unsafe setup header failing to decode,
// rather than the decoder building a code table of four billion entries.
func TestDecodeMalformedVorbis(t *testing.T) {
	t.Parallel()

	stream := check.EmptyCodebookVorbis()

	_, err := decode.Decode(t.Context(), check.StreamBody{Reader: bytes.NewReader(stream)}, audio.CodecOgg)
	require.ErrorIs(t, err, check.ErrBadOgg)
}

// TestDecodeMalformedWAV covers a malformed WAV file failing to decode, rather than the decoder
// reading a block size of 0.
func TestDecodeMalformedWAV(t *testing.T) {
	t.Parallel()

	file := check.ZeroBlockWAV()

	_, err := decode.Decode(t.Context(), check.FileBody{Reader: bytes.NewReader(file)}, audio.CodecWAV)
	require.ErrorIs(t, err, check.ErrBadWAV)
}
