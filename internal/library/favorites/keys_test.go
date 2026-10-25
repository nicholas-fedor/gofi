// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestKeys covers the key of each kind of row, which matches the key of the favorite it would
// be.
func TestKeys(t *testing.T) {
	t.Parallel()

	album := media.Album{Source: sources.LocalKey, Ref: "Air\x1fMoon Safari", Title: "Moon Safari"}
	artist := media.Artist{Source: sources.LocalKey, Ref: "Air", Name: "Air"}
	angel := song("Angel")

	track, err := FromItem(&angel, KindTrack)
	require.NoError(t, err)

	assert.Equal(t, track.Key(), TrackKey(angel.Source, angel.Ref))
	assert.Equal(t, new(FromAlbum(&album)).Key(), AlbumKey(&album))
	assert.Equal(t, new(FromArtist(&artist)).Key(), ArtistKey(&artist))
	assert.Equal(t, Key{Source: sources.RadioKey, Ref: "12", Kind: KindStation}, StationKey(12))
}
