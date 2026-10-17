// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestList covers the list of a data directory without podcasts, then with one, and a list that
// cannot be written, which fails.
func TestList(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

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
