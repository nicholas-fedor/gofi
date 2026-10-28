// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestFavoriteLength covers the length a favorite's row shows: a track's, an album's in total
// minutes, and nothing for an artist or a station.
func TestFavoriteLength(t *testing.T) {
	t.Parallel()

	track := favorites.Favorite{Kind: favorites.KindTrack, Duration: designtest.MinSec(4, 50)}
	album := favorites.Favorite{Kind: favorites.KindAlbum, Duration: designtest.MinSec(74, 26)}
	artist := favorites.Favorite{Kind: favorites.KindArtist}

	assert.Equal(t, "4:50", favoriteLength(&track))
	assert.Equal(t, "74:26", favoriteLength(&album))
	assert.Empty(t, favoriteLength(&artist))
}

// TestFavoritePlays covers which favorites the current item plays: a track by its source and
// Ref, a station by its name, and never an album, an artist or a kind gofi does not know.
func TestFavoritePlays(t *testing.T) {
	t.Parallel()

	track := favorites.Favorite{Source: source.LocalKey, Ref: "/a.flac", Kind: favorites.KindTrack}
	album := favorites.Favorite{Source: source.LocalKey, Ref: "al", Kind: favorites.KindAlbum}
	station := favorites.Favorite{Source: source.RadioKey, Title: "NTS Radio 1", Kind: favorites.KindStation}

	assert.True(t, favoritePlays(&track, &playback.Item{Source: source.LocalKey, Ref: "/a.flac"}))
	assert.False(t, favoritePlays(&track, &playback.Item{}), "nothing plays")
	assert.True(t, favoritePlays(&station, &playback.Item{Source: source.RadioKey, Title: "NTS Radio 1"}))
	assert.False(t, favoritePlays(&album, &playback.Item{Source: source.LocalKey, Ref: "al"}))
	assert.False(t, favoritePlays(&favorites.Favorite{Kind: favorites.Kind(9)}, &playback.Item{}))
}

// TestKindIcon covers the icon of each kind of favorite, as the sidebar shows the view of that
// kind, and the track's for a kind gofi does not know.
func TestKindIcon(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"◉", "♫", "◎", "♪", "♪"}, []string{
		kindIcon(favorites.KindAlbum), kindIcon(favorites.KindArtist), kindIcon(favorites.KindStation),
		kindIcon(favorites.KindTrack), kindIcon(favorites.Kind(9)),
	})
}

// TestFavoriteOrigins covers the source each favorite names: its source's name, Internet radio
// for a station, or why it cannot play.
func TestFavoriteOrigins(t *testing.T) {
	t.Parallel()

	favs := []favorites.Favorite{
		{Source: source.LocalKey, Availability: availability.Available},
		{Source: source.RadioKey, Availability: availability.Available},
		{Source: designtest.GoneServerKey, Availability: availability.SourceGone},
		{Source: source.LocalKey, Availability: availability.Missing},
	}

	assert.Equal(t, []string{"Local", "Internet radio", "source removed", "missing"}, favoriteOrigins(favs, sourceName))
}
