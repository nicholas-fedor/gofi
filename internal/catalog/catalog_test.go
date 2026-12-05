// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// everyKind returns matches of every kind, one of each.
func everyKind() Results {
	return Results{
		Artists: []Artist{{Source: "local", Ref: "a", Name: "Massive Attack", Albums: 2}},
		Albums:  []Album{{Source: "local", Ref: "b", Title: "Blue Lines", Artist: "Massive Attack"}},
		Tracks:  []Track{{Source: "local", Ref: "c", Title: "Safe from Harm", Album: "Blue Lines"}},
		Playlists: []Playlist{
			{Source: "youtube:4", Ref: "PLd", Title: "Trip Hop Classics", Owner: "Trip Hop Nation", Count: 120},
		},
	}
}

// TestKindString covers the names the TUI shows beside a find's scope.
func TestKindString(t *testing.T) {
	t.Parallel()

	for kind, want := range map[Kind]string{
		KindAll: "all", KindArtists: "artists", KindAlbums: "albums", KindTracks: "tracks",
		KindPlaylists: "playlists", Kind(9): "all",
	} {
		assert.Equal(t, want, kind.String())
	}
}

// TestKindKeep covers each kind keeping its own matches and emptying the others, and every
// kind keeping them all.
func TestKindKeep(t *testing.T) {
	t.Parallel()

	all := everyKind()

	// tests lists each kind with the matches it keeps.
	tests := []struct {
		name string
		kind Kind
		want Results
	}{
		{name: "artists", kind: KindArtists, want: Results{Artists: all.Artists}},
		{name: "albums", kind: KindAlbums, want: Results{Albums: all.Albums}},
		{name: "tracks", kind: KindTracks, want: Results{Tracks: all.Tracks}},
		{name: "playlists", kind: KindPlaylists, want: Results{Playlists: all.Playlists}},
		{name: "every kind", kind: KindAll, want: all},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.kind.Keep(all))
		})
	}
}

// TestSupportedSort covers an order the source offers being kept, and any other order, or any
// order of a source that offers none, falling back to recently added for albums and by artist for
// tracks.
func TestSupportedSort(t *testing.T) {
	t.Parallel()

	offered := []AlbumSort{SortAdded, SortName, SortYear}

	// tests lists each chosen order with the order listed.
	tests := []struct {
		// name names the case.
		name string
		// offered is the orders the source offers.
		offered []AlbumSort
		// chosen is the order asked for.
		chosen AlbumSort
		// want is the order listed.
		want AlbumSort
	}{
		{name: "offered", offered: offered, chosen: SortYear, want: SortYear},
		{name: "not offered", offered: offered, chosen: SortPlays, want: SortAdded},
		{name: "none offered", offered: nil, chosen: SortName, want: SortAdded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, SupportedSort(tt.offered, tt.chosen))
		})
	}

	tracks := []TrackSort{TrackArtist, TrackTitle}
	assert.Equal(t, TrackTitle, SupportedSort(tracks, TrackTitle))
	assert.Equal(t, TrackArtist, SupportedSort(tracks, TrackLength))
	assert.Equal(t, TrackArtist, SupportedSort(nil, TrackAlbum))
}

// TestSupportedPlaylistSort covers a playlist order the source offers being kept, any other
// order falling back to the source's default, its first, and a source that offers none listing
// in its own order.
func TestSupportedPlaylistSort(t *testing.T) {
	t.Parallel()

	offered := []PlaylistSort{PlaylistSourceOrder, PlaylistName, PlaylistTracks}

	// tests lists each chosen order with the order listed.
	tests := []struct {
		// name names the case.
		name string
		// offered is the orders the source offers.
		offered []PlaylistSort
		// chosen is the order asked for.
		chosen PlaylistSort
		// want is the order listed.
		want PlaylistSort
	}{
		{name: "offered", offered: offered, chosen: PlaylistTracks, want: PlaylistTracks},
		{name: "not offered", offered: offered, chosen: PlaylistAdded, want: PlaylistSourceOrder},
		{
			name: "default", offered: []PlaylistSort{PlaylistAdded, PlaylistName}, chosen: PlaylistChanged,
			want: PlaylistAdded,
		},
		{name: "none chosen", offered: []PlaylistSort{PlaylistName}, chosen: 0, want: PlaylistName},
		{name: "none offered", offered: nil, chosen: PlaylistName, want: PlaylistSourceOrder},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, SupportedPlaylistSort(tt.offered, tt.chosen))
		})
	}
}

// TestOfferedPlaylistSorts covers the orders a source offers: those it declares, in their order
// and in a new slice, or its own order alone for a source that declares none.
func TestOfferedPlaylistSorts(t *testing.T) {
	t.Parallel()

	declared := []PlaylistSort{PlaylistAdded, PlaylistName}

	assert.Equal(t, declared, OfferedPlaylistSorts(declared))
	assert.Equal(t, []PlaylistSort{PlaylistSourceOrder}, OfferedPlaylistSorts(nil))

	offered := OfferedPlaylistSorts(declared)
	offered[0] = PlaylistTracks

	assert.Equal(t, PlaylistAdded, declared[0])
}
