// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// fakeKindSource is a scripted source that can be asked for one kind of match, and records the
// kinds it is asked for.
type fakeKindSource struct {
	fakeSource

	// kinds are the kinds of the searches of one kind so far.
	kinds []Kind
}

var _ KindSearcher = (*fakeKindSource)(nil)

// SearchKind records the kind and answers with the scripted reply, as Search does.
func (f *fakeKindSource) SearchKind(ctx context.Context, query string, kind Kind, limit int) (sources.Results, error) {
	f.kinds = append(f.kinds, kind)

	return f.Search(ctx, query, limit)
}

// everyKind returns matches of every kind, one of each.
func everyKind() sources.Results {
	return sources.Results{
		Artists: []sources.Artist{{Source: "local", Ref: "a", Name: "Massive Attack", Albums: 2}},
		Albums:  []sources.Album{{Source: "local", Ref: "b", Title: "Blue Lines", Artist: "Massive Attack"}},
		Tracks:  []sources.Track{{Source: "local", Ref: "c", Title: "Safe from Harm", Album: "Blue Lines"}},
		Playlists: []sources.Playlist{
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
		want sources.Results
	}{
		{name: "artists", kind: KindArtists, want: sources.Results{Artists: all.Artists}},
		{name: "albums", kind: KindAlbums, want: sources.Results{Albums: all.Albums}},
		{name: "tracks", kind: KindTracks, want: sources.Results{Tracks: all.Tracks}},
		{name: "playlists", kind: KindPlaylists, want: sources.Results{Playlists: all.Playlists}},
		{name: "every kind", kind: KindAll, want: all},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.kind.Keep(all))
		})
	}
}

// TestNarrow covers a narrowed search: every kind asks the source itself, a source that can be
// asked for one kind is asked for that kind alone, any other source is asked for every kind and
// its answer keeps the one kind, and a failure comes back as the source gave it.
func TestNarrow(t *testing.T) {
	t.Parallel()

	reply := func(context.Context) (sources.Results, error) { return everyKind(), nil }

	plain := &fakeSource{reply: reply}
	assert.Same(t, plain, Narrow(plain, KindAll), "every kind asks the source itself")

	one := &fakeKindSource{reply: reply}
	found, err := Narrow(one, KindAlbums).Search(t.Context(), "blue", 50)
	require.NoError(t, err)
	assert.Equal(t, sources.Results{Albums: everyKind().Albums}, found)
	assert.Equal(t, []Kind{KindAlbums}, one.kinds, "the source is asked for albums alone")
	assert.Equal(t, 50, one.limit)

	found, err = Narrow(plain, KindTracks).Search(t.Context(), "blue", 10)
	require.NoError(t, err)
	assert.Equal(t, sources.Results{Tracks: everyKind().Tracks}, found, "the answer keeps the tracks")
	assert.Equal(t, 1, plain.asked)

	failing := &fakeSource{reply: func(context.Context) (sources.Results, error) {
		return everyKind(), errServer
	}}

	found, err = Narrow(failing, KindArtists).Search(t.Context(), "blue", 10)
	require.ErrorIs(t, err, errServer)
	assert.Equal(t, sources.Results{}, found)

	found, err = Narrow(plain, KindPlaylists).Search(t.Context(), "blue", 10)
	require.NoError(t, err)
	assert.Equal(t, sources.Results{Playlists: everyKind().Playlists}, found, "the answer keeps the playlists")

	answer := Ask(t.Context(), Narrow(plain, KindArtists), "blue", 10, 0)
	require.NoError(t, answer.Err)
	assert.Equal(t, sources.Results{Artists: everyKind().Artists}, answer.Results, "Ask takes a narrowed source")
}
