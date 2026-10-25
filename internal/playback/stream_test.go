// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// grooveSalad is what a station's stream says about itself.
var grooveSalad = media.Live{
	Name:        "SomaFM: Groove Salad",
	Genre:       "Ambient",
	Description: "Ambient beats & grooves",
	Format:      media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	Variable:    false,
	ICY:         true,
}

// streamKeys returns the keys of the streams the controller keeps, sorted.
//
// Parameters:
//   - t: the test.
//   - h: the harness.
//
// Returns:
//   - []string: the keys.
func streamKeys(t *testing.T, h *harness) []string {
	t.Helper()

	var keys []string

	err := h.c.view(t.Context(), func(context.Context) error {
		for key := range h.c.streams {
			keys = append(keys, key)
		}

		return nil
	})
	require.NoError(t, err)

	slices.Sort(keys)

	return keys
}

// TestSetStream covers a stream's details showing while its entry is current, with a new
// snapshot version, and the next entry's stream, opened ahead for gapless playback, keeping its
// own details without hiding the current one's.
func TestSetStream(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"station": testRate * 4, "next": testRate * 4})
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station", "next"), 0))

	before := h.settle(t)
	assert.Equal(t, media.Live{}, before.Stream, "nothing is known before the stream says")

	require.NoError(t, h.c.SetStream(ctx, "test", "station", grooveSalad))

	st := h.settle(t)
	assert.Equal(t, grooveSalad, st.Stream)
	assert.Greater(t, st.Version, before.Version, "taking the details publishes a snapshot")

	lossless := media.Live{
		Name: "", Genre: "", Description: "", Format: media.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Variable: true, ICY: false,
	}
	require.NoError(t, h.c.SetStream(ctx, "test", "next", lossless))

	st = h.settle(t)
	assert.Equal(t, grooveSalad, st.Stream, "the next stream's details wait for its entry")

	require.NoError(t, h.c.Next(ctx))

	st = h.settle(t)
	assert.Equal(t, lossless, st.Stream)
}

// TestSetStreamSubscribers covers subscribers receiving the stream's details in the snapshot
// that follows them.
func TestSetStreamSubscribers(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"station": testRate * 4})
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station"), 0))
	// The open's result publishes too, so let it come before the subscription is read.
	h.settle(t)

	states, err := h.c.Subscribe(ctx)
	require.NoError(t, err)

	<-states

	require.NoError(t, h.c.SetStream(ctx, "test", "station", grooveSalad))

	st := <-states
	assert.Equal(t, grooveSalad, st.Stream)
}

// TestSetStreamPrunes covers dropping the details of streams no queue entry plays, so a long
// session of stations does not hold every stream it ever opened, and an entry that is not a
// live stream showing none.
func TestSetStreamPrunes(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"station": testRate * 4, "song": testRate * 4})
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station", "song"), 0))
	require.NoError(t, h.c.SetStream(ctx, "test", "station", grooveSalad))
	require.NoError(t, h.c.SetStream(ctx, "test", "gone", grooveSalad))
	assert.Equal(t, []string{streamKey("test", "station")}, streamKeys(t, h),
		"a stream no entry plays is dropped")

	require.NoError(t, h.c.Next(ctx))

	st := h.settle(t)
	assert.Equal(t, media.Live{}, st.Stream, "an entry that is not a live stream shows none")

	station := st.Queue[0].ID
	require.NoError(t, h.c.Remove(ctx, station))
	require.NoError(t, h.c.SetStream(ctx, "test", "song", grooveSalad))
	assert.Equal(t, []string{streamKey("test", "song")}, streamKeys(t, h),
		"a removed entry's stream is dropped with the next report")
}

// TestSetStreamClosed covers the call failing once the controller has stopped.
func TestSetStreamClosed(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{})
	h.stop()

	require.ErrorIs(t, h.c.SetStream(t.Context(), "test", "station", grooveSalad), ErrClosed)
}
