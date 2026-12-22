// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// failingWriter fails every write.
type failingWriter struct{}

// errFull is what a full disk fails a write with.
var errFull = errors.New("disk full")

// TestList covers the list of a data directory without podcasts and then with one, and a list that
// cannot be written, which fails.
func TestList(t *testing.T) {
	t.Parallel()

	data := storetest.DataDir(t)

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	var out bytes.Buffer

	require.NoError(t, listPodcasts(t.Context(), &out, sess))
	assert.Equal(t, "No podcasts yet. Add one with gofi podcast add.\n", out.String())
	require.NoError(t, sess.Close())

	feed := newFeed(t, "Alpha", &atomic.Bool{})
	require.NoError(t, addURL(t, &out, data, feed))

	sess, err = session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	out.Reset()
	require.NoError(t, listPodcasts(t.Context(), &out, sess))
	assert.Equal(t, "Alpha    1 episode  "+feed+"\n", out.String())

	require.ErrorIs(t, listPodcasts(t.Context(), failingWriter{}, sess), errFull)
}

// Write fails.
//
// Returns:
//   - int: always 0.
//   - error: always the failure of a full disk.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// TestFormats covers how episode counts are shown.
func TestFormats(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 episode", episodeCount(1))
	assert.Equal(t, "0 episodes", episodeCount(0))
	assert.Equal(t, "1,200 episodes", episodeCount(1200))
}
