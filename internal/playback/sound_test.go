// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestMute covers SetMuted. Muting sets the output's gain to 0 and leaves the volume as the level
// to return to, and unmuting brings that level back. A volume change ends the mute at the new
// level. Restoring a saved queue leaves the output unmuted.
func TestMute(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.SetVolume(ctx, 0.72))

	require.NoError(t, h.c.SetMuted(ctx, true))

	st := h.settle(t)
	assert.True(t, st.Muted)
	assert.InDelta(t, 0.72, st.Volume, 0, "the volume is the level to return to")
	assert.InDelta(t, 0.0, st.OutputVolume(), 0)
	assert.InDelta(t, 0.0, h.sink.Volume(), 0, "the output is silent")

	require.NoError(t, h.c.SetMuted(ctx, false))

	st = h.settle(t)
	assert.False(t, st.Muted)
	assert.InDelta(t, 0.373248, h.sink.Volume(), 1e-12, "unmuting brings the level back")

	require.NoError(t, h.c.SetMuted(ctx, true))
	require.NoError(t, h.c.SetVolume(ctx, 0.5))

	st = h.settle(t)
	assert.False(t, st.Muted, "a volume change ends the mute")
	assert.InDelta(t, 0.125, h.sink.Volume(), 1e-12)

	require.NoError(t, h.c.SetMuted(ctx, true))
	require.NoError(t, h.c.Restore(ctx, &queue.Saved{Items: items("a"), Current: 0, Volume: 0.3}))

	st = h.settle(t)
	assert.False(t, st.Muted, "a restored queue plays unmuted")
	assert.InDelta(t, 0.027, h.sink.Volume(), 1e-12)
}
