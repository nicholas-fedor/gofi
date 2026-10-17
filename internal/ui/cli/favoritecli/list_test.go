// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favoritecli

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestList covers listing the favorites of one kind, which leaves the kind out and marks the
// file that is gone, a listing whose output fails, and one of a database that is closed.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	saveCurrent(t, data)

	var out bytes.Buffer

	require.NoError(t, Add(ctx, &out, data, favorites.Target{Station: "", Kind: favorites.KindTrack}))

	sess, err := session.OpenReadOnly(ctx, data)
	require.NoError(t, err)

	out.Reset()
	require.NoError(t, List(ctx, &out, sess, favorites.KindTrack))
	assert.Equal(t, "Roads  Portishead  Dummy  5:00  missing\n", out.String())

	require.ErrorIs(t, List(ctx, failingWriter{}, sess, favorites.AnyKind), errFull)
	require.ErrorIs(t, List(ctx, failingWriter{}, sess, favorites.KindAlbum), errFull)

	require.NoError(t, sess.Close())
	require.Error(t, List(ctx, io.Discard, sess, favorites.AnyKind))
}

// TestClock covers the lengths a listing shows.
func TestClock(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", clock(0))
	assert.Equal(t, "5:00", clock(5*time.Minute))
	assert.Equal(t, "1:02:03", clock(time.Hour+2*time.Minute+3*time.Second))
}
