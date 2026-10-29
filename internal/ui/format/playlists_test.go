// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTracks covers a track count with its noun, an empty count included. A playlist's delete
// dialog names that count.
func TestTracks(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0 tracks", Tracks(0))
	assert.Equal(t, "1 track", Tracks(1))
	assert.Equal(t, "1,287 tracks", Tracks(1287))
}
