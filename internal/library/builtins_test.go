// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Keys of the sources of the built-in lists' rows.
const (
	// youtubeKey is a YouTube account's key.
	youtubeKey = "youtube:1"
	// serverKey is a Navidrome server's key.
	serverKey = "subsonic:1"
	// goneKey is the key of a server the user removed.
	goneKey = "subsonic:9"
)

// favoritesList returns Favorites as its board lists its first rows: Reckoner, In Rainbows,
// Dissolved Girl, Groove Salad, Massive Attack, Teardrop from the removed server, Mezzanine and
// Hyperballad.
//
// Returns:
//   - OpenList: the list.
func favoritesList() OpenList {
	// rows lists each favorite's title, source, kind and whether it can still play.
	rows := []struct {
		title, source string
		kind          favorites.Kind
		found         availability.Availability
	}{
		{"Reckoner", source.LocalKey, favorites.KindTrack, availability.Available},
		{"In Rainbows", source.LocalKey, favorites.KindAlbum, availability.Available},
		{"Dissolved Girl", youtubeKey, favorites.KindTrack, availability.Available},
		{"Groove Salad", source.RadioKey, favorites.KindStation, availability.Available},
		{"Massive Attack", serverKey, favorites.KindArtist, availability.Available},
		{"Teardrop", goneKey, favorites.KindTrack, availability.SourceGone},
		{"Mezzanine", serverKey, favorites.KindAlbum, availability.Available},
		{"Hyperballad", youtubeKey, favorites.KindTrack, availability.Available},
	}

	list := OpenList{
		Origin: catalog.Origin{Source: source.PlaylistsKey, Ref: FavoritesRef}, Gone: nil, Ref: FavoritesRef,
		Tracks: nil, Entries: nil, Favorites: nil, Played: Plays{Plays: nil, Found: nil},
	}

	for i, row := range rows {
		fav := favorites.Favorite{
			Source: row.source, Ref: fmt.Sprintf("fav-%03d", i), Title: row.title, Kind: row.kind,
			Availability: row.found,
		}

		list.Favorites = append(list.Favorites, fav)
		list.Tracks = append(list.Tracks, fav.AsTrack())
	}

	return list
}

// recentList returns Recently played as its board lists its first rows: Dissolved Girl, Teardrop,
// two plays of Groove Salad, and the plays after them, the last of Teardrop from the removed
// server.
//
// Returns:
//   - OpenList: the list.
func recentList() OpenList {
	// rows lists each play's title, source and whether it can still play.
	rows := []struct {
		title, source string
		found         availability.Availability
	}{
		{"Dissolved Girl", youtubeKey, availability.Available},
		{"Teardrop", youtubeKey, availability.Available},
		{"Bonobo - Kerala", source.RadioKey, availability.Available},
		{"Tycho - Awake", source.RadioKey, availability.Available},
		{"Reckoner", source.LocalKey, availability.Available},
		{"Glory Box", serverKey, availability.Available},
		{"Roygbiv", source.LocalKey, availability.Available},
		{"Svefn-g-englar", source.LocalKey, availability.Available},
		{"Four Tet - Baby", source.RadioKey, availability.Available},
		{"Hyperballad", youtubeKey, availability.Available},
		{"Kiara", youtubeKey, availability.Available},
		{"Unfinished Sympathy", source.LocalKey, availability.Available},
		{"Teardrop", goneKey, availability.SourceGone},
	}

	list := OpenList{
		Origin: catalog.Origin{Source: source.PlaylistsKey, Ref: RecentRef}, Gone: nil, Ref: RecentRef,
		Tracks: nil, Entries: nil, Favorites: nil, Played: Plays{Plays: nil, Found: nil},
	}

	for i, row := range rows {
		play := history.Play{Source: row.source, Ref: fmt.Sprintf("play-%03d", i), Title: row.title}

		list.Played.Plays = append(list.Played.Plays, play)
		list.Played.Found = append(list.Played.Found, row.found)
		list.Tracks = append(list.Tracks, PlayTrack(&play))
	}

	return list
}

// lateNightEntries returns the 27 entries of the Late Night playlist, one per track, as its
// board lists them. The entries at 4 and 19 are Glory Box, from the removed server.
//
// Returns:
//   - []playlists.Entry: the entries, in playlist order.
func lateNightEntries() []playlists.Entry {
	entries := make([]playlists.Entry, 0, 27)

	for i := range 27 {
		item := queue.Item{Source: youtubeKey, Ref: fmt.Sprintf("late-%02d", i), Title: fmt.Sprintf("Track %d", i)}
		found := availability.Available

		if i%15 == 4 {
			item.Source, item.Title, found = goneKey, "Glory Box", availability.SourceGone
		}

		entries = append(entries, playlists.Entry{Item: item, Position: i, Availability: found})
	}

	return entries
}

// TestBuiltinQueue covers what Favorites and Recently played queue. They queue their tracks that
// can still play, from the row under the cursor or the first after it that can. Each item names
// the list as where it was queued from. Nothing is queued for a station or a row past the end.
// Another playlist's row is queued from that playlist's own origin.
func TestBuiltinQueue(t *testing.T) {
	t.Parallel()

	favs := favoritesList()

	item, ok := favs.Item(0)
	require.True(t, ok)
	assert.Equal(t, "Reckoner", item.Title)
	assert.Equal(t, catalog.Origin{Source: source.PlaylistsKey, Ref: FavoritesRef}, item.From)

	for _, at := range []int{1, 3, 5, -1, len(favs.Tracks)} {
		_, ok = favs.Item(at)
		assert.False(t, ok, "row %d plays no track", at)
	}

	items, start := favs.Queue(3)
	require.NotEmpty(t, items)
	assert.Equal(t, "Hyperballad", items[start].Title, "the first track after the station that can play")

	items, start = favs.Queue(len(favs.Tracks))
	assert.Len(t, items, start, "no track plays from past the end")

	recent := recentList()

	_, ok = recent.Item(2)
	assert.False(t, ok, "a station's play queues no track")

	_, ok = recent.Item(12)
	assert.False(t, ok, "a play whose source is gone queues nothing")

	item, ok = recent.Item(1)
	require.True(t, ok)
	assert.Equal(t, "Teardrop", item.Title)

	recent.Played.Found = recent.Played.Found[:1]
	assert.False(t, recent.playPlays(1), "a play whose availability is not known does not play")

	liked := favoritesList()
	liked.Origin, liked.Ref, liked.Favorites = catalog.Origin{Source: youtubeKey, Ref: "LL"}, "", nil

	item, ok = liked.Item(3)
	require.True(t, ok, "another playlist's track plays as a track")
	assert.Equal(t, liked.Origin, item.From, "another playlist is no list of gofi's own")
}

// TestEntryQueueFrom covers the queue items of a gofi playlist's entries that can still play.
// They start from the one at an entry or the first after it that can, or past the end when none
// can.
func TestEntryQueueFrom(t *testing.T) {
	t.Parallel()

	entries := lateNightEntries()

	items, start := (&OpenList{Entries: entries}).Queue(4)
	assert.Len(t, items, len(entries)-2)
	assert.Equal(t, 4, start, "the entry after Glory Box plays first")
	assert.Equal(t, entries[5].Item, items[start])

	items, start = (&OpenList{Entries: entries[4:5]}).Queue(0)
	assert.Empty(t, items)
	assert.Equal(t, 0, start, "no entry can play")
}
