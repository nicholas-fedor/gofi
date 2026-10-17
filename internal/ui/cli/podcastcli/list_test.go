// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"bytes"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestListEmpty covers the lists of a data directory without podcasts, and of a podcast without
// episodes.
func TestListEmpty(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	var out bytes.Buffer

	require.NoError(t, List(t.Context(), &out, sess))
	assert.Equal(t, "No podcasts yet. Add one with gofi podcast add.\n", out.String())

	require.ErrorIs(t, Episodes(t.Context(), &out, sess, "nothing", 0), podcasts.ErrNoPodcast)
}

// TestEpisodesFailingWriter covers listing to a writer that fails.
func TestEpisodesFailingWriter(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &atomic.Bool{})))

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	require.ErrorIs(t, Episodes(t.Context(), failingWriter{}, sess, "Alpha", 0), errFull)
	require.ErrorIs(t, List(t.Context(), failingWriter{}, sess), errFull)
}

// TestFormats covers how lengths, dates, counts and progress are shown.
func TestFormats(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", clock(0))
	assert.Equal(t, "0:09", clock(9*time.Second))
	assert.Equal(t, "18:30", clock(18*time.Minute+30*time.Second))
	assert.Equal(t, "1:02:03", clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "-", dateText(time.Time{}))
	assert.Equal(t, "2026-10-09", dateText(time.Date(2026, time.October, 9, 7, 0, 0, 0, time.UTC)))
	assert.Equal(t, "1 episode", episodeCount(1))
	assert.Equal(t, "0 episodes", episodeCount(0))
	assert.Equal(t, "played", progressText(&podcasts.Episode{Finished: true, Position: time.Minute}))
	assert.Equal(t, "at 1:00", progressText(&podcasts.Episode{Position: time.Minute}))
	assert.Equal(t, "new", progressText(&podcasts.Episode{}))
}
