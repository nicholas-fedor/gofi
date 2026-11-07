// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestFrame covers what the parts' draws take beside their own state: the playback state, the
// marks, and player controls whose zones do what their keys do.
func TestFrame(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	vw := view{tabs: tabSpecs()}
	frame := vw.frame(&st)

	assert.Same(t, &st, frame.Playback)
	assert.Same(t, &vw.marks, frame.Marks)
	assert.Equal(t, chrome.TransportZone{Key: "n"}, frame.Control("n"))
}
