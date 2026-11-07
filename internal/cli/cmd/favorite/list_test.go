// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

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

// TestList covers these listings:
//   - the favorites of one kind, which leaves the kind out and marks the file that is gone.
//   - a listing whose output fails.
//   - a listing of a database that is closed.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	saveCurrent(t, data)

	var out bytes.Buffer

	require.NoError(t, addFavorite(ctx, &out, data, favorites.Target{Station: "", Kind: favorites.KindTrack}))

	sess, err := session.OpenReadOnly(ctx, data)
	require.NoError(t, err)

	out.Reset()
	require.NoError(t, listFavorites(ctx, &out, sess, favorites.KindTrack))
	assert.Equal(t, "Roads  Portishead  Dummy  5:00  missing\n", out.String())

	require.ErrorIs(t, listFavorites(ctx, failingWriter{}, sess, favorites.AnyKind), errFull)
	require.ErrorIs(t, listFavorites(ctx, failingWriter{}, sess, favorites.KindAlbum), errFull)

	require.NoError(t, sess.Close())
	require.Error(t, listFavorites(ctx, io.Discard, sess, favorites.AnyKind))
}

// TestLength covers the lengths a listing shows, and the dash for one that is not known.
func TestLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", length(&favorites.Favorite{Duration: 0}))
	assert.Equal(t, "5:00", length(&favorites.Favorite{Duration: 5 * time.Minute}))
	assert.Equal(t, "1:02:03", length(&favorites.Favorite{Duration: time.Hour + 2*time.Minute + 3*time.Second}))
}
