// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// everyKind returns one match of every kind.
//
// Returns:
//   - Results: the matches.
func everyKind() Results {
	return Results{
		Artists: []Artist{{Source: "local", Ref: "a", Name: "Massive Attack", Albums: 2}},
		Albums:  []Album{{Source: "local", Ref: "b", Title: "Blue Lines", Artist: "Massive Attack"}},
		Tracks:  []Track{{Source: "local", Ref: "c", Title: "Safe from Harm", Album: "Blue Lines"}},
		Playlists: []Playlist{
			{Source: "youtube:4", Ref: "PLd", Title: "Trip Hop Classics", Owner: "Trip Hop Nation", Count: 120, Smart: false, ReadOnly: false},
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

// TestKindKeep covers each kind keeping the matches of that kind and emptying the others, and every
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

// TestPlaylistOrigin covers the origin of a playlist's items, made of its source's key and its ref.
func TestPlaylistOrigin(t *testing.T) {
	t.Parallel()

	playlist := Playlist{Source: "subsonic:3", Ref: "pl-1", Title: "Focus", Owner: "nick", Count: 64}

	assert.Equal(t, Origin{Source: "subsonic:3", Ref: "pl-1"}, playlist.Origin())
	assert.Equal(t, Origin{}, (&Playlist{}).Origin(), "no playlist has no origin")
}

// TestReversiblePlaylistSorts covers the playlist orders a source also lists the other way, which
// is every order it offers but its own, in a new slice.
func TestReversiblePlaylistSorts(t *testing.T) {
	t.Parallel()

	offered := []PlaylistSort{PlaylistSourceOrder, PlaylistName, PlaylistTracks}

	assert.Equal(t, []PlaylistSort{PlaylistName, PlaylistTracks}, ReversiblePlaylistSorts(offered))
	assert.Equal(t, []PlaylistSort{PlaylistSourceOrder, PlaylistName, PlaylistTracks}, offered, "the offered orders stay")
	assert.Empty(t, ReversiblePlaylistSorts(OfferedPlaylistSorts(nil)), "a source's own order alone")
}

// TestOfferedPlaylistSorts covers the orders a source offers. Those are the ones it declares, in
// their order and in a new slice. A source that declares none offers its own order alone.
func TestOfferedPlaylistSorts(t *testing.T) {
	t.Parallel()

	declared := []PlaylistSort{PlaylistAdded, PlaylistName}

	assert.Equal(t, declared, OfferedPlaylistSorts(declared))
	assert.Equal(t, []PlaylistSort{PlaylistSourceOrder}, OfferedPlaylistSorts(nil))

	offered := OfferedPlaylistSorts(declared)
	offered[0] = PlaylistTracks

	assert.Equal(t, PlaylistAdded, declared[0])
}

// TestPlaylistEditable covers which edits a playlist's source takes. A plain playlist takes every
// edit, a smart one takes a new name or a delete, and a read-only one takes none.
func TestPlaylistEditable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		playlist Playlist
		editable bool
		entries  bool
	}{
		{name: "plain", playlist: Playlist{Smart: false, ReadOnly: false}, editable: true, entries: true},
		{name: "smart", playlist: Playlist{Smart: true, ReadOnly: false}, editable: true, entries: false},
		{name: "read-only", playlist: Playlist{Smart: false, ReadOnly: true}, editable: false, entries: false},
		{name: "both", playlist: Playlist{Smart: true, ReadOnly: true}, editable: false, entries: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.editable, tt.playlist.Editable())
			assert.Equal(t, tt.entries, tt.playlist.EntriesEditable())
		})
	}
}
