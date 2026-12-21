// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestArt covers the covers of the items that play a public feed's episodes. An episode shows its
// own image, and one without an image shows the podcast's cover. An image the host does not have, one
// that is no picture, and a podcast that is gone count as no art, which the art cache remembers.
func TestArt(t *testing.T) {
	t.Parallel()

	src, _, _ := subscribed(t, newHost(t))

	// The episodes are numbered from the newest.
	for number, want := range map[string]string{"1": "episode picture", "2": "cover picture"} {
		body, kind, err := src.Art(t.Context(), ipctest.Played(t, src.db, "Song Exploder", number).AlbumRef)
		require.NoError(t, err)

		got, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		assert.Equal(t, want, string(got))
		assert.Equal(t, "image/png", kind)
	}

	for _, number := range []string{"3", "4"} {
		_, _, err := src.Art(t.Context(), ipctest.Played(t, src.db, "Song Exploder", number).AlbumRef)
		require.ErrorIs(t, err, source.ErrNoArt, number)
	}

	_, _, err := src.Art(t.Context(), "9999")
	require.ErrorIs(t, err, source.ErrNoArt)

	_, _, err = src.Art(t.Context(), "https://cdn.example/a.png")
	require.ErrorIs(t, err, podcasts.ErrBadRef)
}

// TestArtPrivate covers the cover of a private feed's episode, whose address the source finds in the
// feed. A failure hides the token in the address.
func TestArtPrivate(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	src, _, _ := subscribedPrivate(t, served)
	ref := ipctest.Played(t, src.db, "Members Only", "1").AlbumRef

	body, _, err := src.Art(t.Context(), ref)
	require.NoError(t, err)

	got, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "cover picture", string(got))

	served.server.Close()

	_, _, err = src.Art(t.Context(), ref)
	require.Error(t, err)
	require.NotErrorIs(t, err, source.ErrNoArt, "the art cache may ask again")
	assert.NotContains(t, err.Error(), testToken)
}
