// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestArt covers a podcast's cover art: the image its feed names, with its media type, and no
// art for a ref that names no podcast with art.
func TestArt(t *testing.T) {
	t.Parallel()

	source, _, _ := subscribed(t, newHost(t))

	page, err := source.Albums(t.Context(), sources.AlbumQuery{Limit: 1})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)

	image, kind, err := source.Art(t.Context(), page.Items[0].Ref)
	require.NoError(t, err)

	data, err := io.ReadAll(image)
	require.NoError(t, err)
	require.NoError(t, image.Close())

	assert.Equal(t, "image/png", kind)
	assert.Contains(t, string(data), "PNG")

	_, _, err = source.Art(t.Context(), "bad")
	require.Error(t, err)

	_, _, err = source.Art(t.Context(), "999")
	require.Error(t, err)
}

// TestArtPrivate covers a private feed's cover art, whose address its row does not keep: the
// source's library finds it in a fresh fetch of the feed.
func TestArtPrivate(t *testing.T) {
	t.Parallel()

	served := newHost(t)
	source, podcast, _ := subscribedPrivate(t, served)
	require.Empty(t, podcast.ImageURL)

	image, kind, err := source.Art(t.Context(), podcasts.Ref(podcast.ID))
	require.NoError(t, err)
	require.NoError(t, image.Close())
	assert.Equal(t, "image/png", kind)
}
