// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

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

// TestEpisodes covers listing a podcast's episodes and a name that matches no podcast. It also
// covers a list that cannot be written, which fails.
func TestEpisodes(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &atomic.Bool{})))

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	out.Reset()
	require.NoError(t, listEpisodes(t.Context(), &out, sess, "alpha", 0))
	assert.Equal(t, "1  -  -  new  One\n", out.String())

	require.ErrorIs(t, listEpisodes(t.Context(), &out, sess, "nothing", 0), podcasts.ErrNoPodcast)
	require.ErrorIs(t, listEpisodes(t.Context(), failingWriter{}, sess, "Alpha", 0), errFull)
}

// TestEpisodeText covers how an episode's date and progress are shown.
func TestEpisodeText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", dateText(time.Time{}))
	assert.Equal(t, "2026-10-09", dateText(time.Date(2026, time.October, 9, 7, 0, 0, 0, time.UTC)))
	assert.Equal(t, "played", progressText(&podcasts.Episode{Finished: true, Position: time.Minute}))
	assert.Equal(t, "at 1:00", progressText(&podcasts.Episode{Position: time.Minute}))
	assert.Equal(t, "new", progressText(&podcasts.Episode{}))
}
