// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// TestEntriesTake covers a walk's reads of an index of 1,200 tracks.
//
// It takes three pages, whose paths taken in order each find their entry. A path that is not in the
// index finds none. Every entry passed on the way is listed as gone once, and so are the ones left
// when the walk ends.
//
// The walk leaves out the tracks of a folder whose name starts with the music folder's, and the
// tracks of another music folder inside it.
func TestEntriesTake(t *testing.T) {
	t.Parallel()

	scanner := New(newStore(t))

	const held = 1200

	tracks, all := make([]local.Track, 0, held+2), make([]string, 0, held)

	for i := range held {
		path := filepath.FromSlash(fmt.Sprintf("/music/Artist/%04d.flac", i))

		all = append(all, path)
		tracks = append(tracks, local.Track{Path: path, Root: "/music", Title: "Track", Codec: "flac", Size: int64(i)})
	}

	tracks = append(tracks,
		local.Track{Path: "/music2/a.flac", Root: "/music2", Title: "Track", Codec: "flac"},
		local.Track{Path: "/music/Nested/a.flac", Root: "/music/Nested", Title: "Track", Codec: "flac"})

	require.NoError(t, scanner.upsert(t.Context(), tracks))

	index := scanner.entriesUnder("/music", ".")
	found := make([]string, 0, held)

	for i := 0; i < 900; i += 3 {
		entry, ok, err := index.take(t.Context(), all[i])
		require.NoError(t, err)
		require.True(t, ok, all[i])
		assert.Equal(t, int64(i), entry.version.size)
		assert.True(t, entry.probed)

		found = append(found, all[i])

		_, ok, err = index.take(t.Context(), all[i]+".new")
		require.NoError(t, err)
		require.False(t, ok, "the index lacks the file")
	}

	require.NoError(t, index.rest(t.Context()))

	assert.Len(t, found, 300)
	assert.Len(t, index.gone, 900)
	assert.True(t, slices.IsSorted(index.gone), "the entries are listed in path order")
	assert.ElementsMatch(t, all, append(found, index.gone...), "each entry is found or listed as gone once")

	last, err := index.peek(t.Context())
	require.NoError(t, err)
	assert.Nil(t, last, "the index holds no more")
}

// TestEntriesUnder covers which entries each start inside a music folder reads:
//   - a folder's own tracks, without those of a folder whose name starts with its name.
//   - a file's one entry.
//   - every track of a music folder that is the filesystem's root.
func TestEntriesUnder(t *testing.T) {
	t.Parallel()

	scanner := New(newStore(t))

	paths := []string{
		"/music/Album (Deluxe)/01.flac", "/music/Album.flac", "/music/Album/01.flac", "/music/Album/CD 1/01.flac",
		"/music/Album/CD 1/02.flac", "/music/Album0/01.flac",
	}

	tracks := make([]local.Track, 0, len(paths)+2)
	for _, path := range paths {
		tracks = append(tracks, local.Track{
			Path: filepath.FromSlash(path), Root: "/music", Title: "Track", Codec: "flac",
		})
	}

	tracks = append(tracks,
		local.Track{Path: filepath.FromSlash("/ top/a.flac"), Root: "/", Title: "Track", Codec: "flac"},
		local.Track{Path: filepath.FromSlash("/top.flac"), Root: "/", Title: "Track", Codec: "flac"})

	require.NoError(t, scanner.upsert(t.Context(), tracks))

	// tests lists each start and the paths of the entries read under it, in order.
	tests := []struct {
		// name names the case.
		name string
		// root is the music folder.
		root string
		// start is the folder or file inside root.
		start string
		// want is the paths read.
		want []string
	}{
		{name: "whole folder", root: "/music", start: ".", want: paths},
		{
			name: "folder", root: "/music", start: "Album",
			want: []string{"/music/Album/01.flac", "/music/Album/CD 1/01.flac", "/music/Album/CD 1/02.flac"},
		},
		{
			name: "subfolder", root: "/music", start: "Album/CD 1",
			want: []string{"/music/Album/CD 1/01.flac", "/music/Album/CD 1/02.flac"},
		},
		{name: "file", root: "/music", start: "Album.flac", want: []string{"/music/Album.flac"}},
		{name: "part of a name", root: "/music", start: "Alb", want: nil},
		{name: "filesystem root", root: "/", start: ".", want: []string{"/ top/a.flac", "/top.flac"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			held := scanner.entriesUnder(tt.root, tt.start)

			// A backslash sorts after the names a slash sorts before.
			var want []string
			for _, path := range tt.want {
				want = append(want, filepath.FromSlash(path))
			}

			slices.Sort(want)

			require.NoError(t, held.rest(t.Context()))
			assert.Equal(t, want, held.gone)
		})
	}
}
