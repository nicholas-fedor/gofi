// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestStrings covers the String methods of Status and Repeat, including unknown values.
func TestStrings(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "playing", StatusPlaying.String())
	assert.Equal(t, "paused", StatusPaused.String())
	assert.Equal(t, "stopped", StatusStopped.String())
	assert.Equal(t, "unknown", Status(9).String())
	assert.Equal(t, "all", RepeatAll.String())
	assert.Equal(t, "one", RepeatOne.String())
	assert.Equal(t, "off", RepeatOff.String())
	assert.Equal(t, "unknown", Repeat(9).String())
}
