// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// failingWriter fails every write.
type failingWriter struct{}

// errFull is what a full disk fails a write with.
var errFull = errors.New("disk full")

// Write fails.
//
// Returns:
//   - int: always 0.
//   - error: always errFull.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// TestFormats covers how lengths and episode counts are shown.
func TestFormats(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", lengthText(0))
	assert.Equal(t, "0:09", lengthText(9*time.Second))
	assert.Equal(t, "18:30", lengthText(18*time.Minute+30*time.Second))
	assert.Equal(t, "1:02:03", lengthText(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "1 episode", episodeCount(1))
	assert.Equal(t, "0 episodes", episodeCount(0))
	assert.Equal(t, "1,200 episodes", episodeCount(1200))
}
