// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestKeys covers the key of each kind of row, which matches the key of the favorite it would
// be.
func TestKeys(t *testing.T) {
	t.Parallel()

	album := catalog.Album{Source: source.LocalKey, Ref: "Air\x1fMoon Safari", Title: "Moon Safari"}
	artist := catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}
	angel := song("Angel")

	track, err := FromItem(&angel, KindTrack)
	require.NoError(t, err)

	assert.Equal(t, track.Key(), TrackKey(angel.Source, angel.Ref))
	assert.Equal(t, new(FromAlbum(&album)).Key(), AlbumKey(&album))
	assert.Equal(t, new(FromArtist(&artist)).Key(), ArtistKey(&artist))
	assert.Equal(t, Key{Source: source.RadioKey, Ref: "12", Kind: KindStation}, StationKey(12))
	assert.Equal(t, Key{Source: source.RadioKey, Ref: "https://fip.example/s", Kind: KindStation},
		StreamKey("https://fip.example/s"))
}

// TestKeyStream covers which keys are a queued radio stream's: a stream's, but not a station's
// by its ID nor a track's.
func TestKeyStream(t *testing.T) {
	t.Parallel()

	assert.True(t, StreamKey("https://groove.example/stream").stream())
	assert.False(t, StationKey(7).stream())
	assert.False(t, TrackKey(source.LocalKey, "a.flac").stream())
}
