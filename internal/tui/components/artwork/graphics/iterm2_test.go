// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"encoding/base64"
	"image/png"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEncodeITerm2 covers a picture as an iTerm2 inline image. It is sized in cells and stretched
// to fill them, and its payload is the picture as a PNG file.
func TestEncodeITerm2(t *testing.T) {
	t.Parallel()

	img := picture(12, 18)

	seq, err := encodeITerm2(img, 4, 3)
	require.NoError(t, err)

	head, payload, ok := strings.Cut(seq, ":")
	require.True(t, ok)
	require.True(t, strings.HasPrefix(head, "\x1b]1337;File="), "%.40q", seq)

	for _, option := range []string{"width=4", "height=3", "preserveAspectRatio=0", "inline=1", "doNotMoveCursor=1"} {
		assert.Contains(t, strings.Split(strings.TrimPrefix(head, "\x1b]1337;File="), ";"), option)
	}

	payload, ok = strings.CutSuffix(payload, "\a")
	require.True(t, ok, "the sequence ends with BEL")

	got, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload)))
	require.NoError(t, err)
	require.Equal(t, img.Bounds(), got.Bounds())
	assert.Equal(t, img.At(7, 11), got.At(7, 11))
}
