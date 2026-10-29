// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBoardAlbums covers the local albums of the Albums boards. The named ones come first with
// their genres, track counts and added times. The rest pad the list to the boards' count.
func TestBoardAlbums(t *testing.T) {
	t.Parallel()

	albums := BoardAlbums()
	require.Len(t, albums, AlbumsCount)

	moon := albums[AlbumsCursor]
	assert.Equal(t, "Moon Safari", moon.Title)
	assert.Equal(t, "Downtempo", moon.Genre)
	assert.Equal(t, 10, moon.Tracks)
	assert.Equal(t, BoardNow().Add(-daysAgo(0)-35*time.Hour), moon.Added)
	assert.Equal(t, "Album", albums[AlbumsCount-1].Title)
}
