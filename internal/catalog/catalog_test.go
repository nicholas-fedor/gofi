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
