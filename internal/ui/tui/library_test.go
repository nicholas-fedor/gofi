// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// testTrack returns an indexed track of the Moon Safari album.
//
// Parameters:
//   - path: the file path.
//   - title: the track title.
//
// Returns:
//   - library.Track: the track.
func testTrack(path, title string) library.Track {
	return library.Track{
		ModTime: time.Time{}, Path: path, Root: "", Title: title, Artist: "Air", Album: "Moon Safari",
		AlbumArtist: "Air", Genre: "", Codec: "flac", ID: 0, Size: 0, Duration: mmss(4, 0),
		TrackNo: 0, DiscNo: 0, Year: 1998,
	}
}

// TestLoadAlbums covers a successful load delivering the albums and a failed one delivering
// the wrapped error.
func TestLoadAlbums(t *testing.T) {
	t.Parallel()

	albums := designAlbums()[:2]

	lib := mocks.NewMockLibrary(t)
	lib.EXPECT().Albums(mock.Anything).Return(albums, nil).Once()
	lib.EXPECT().Albums(mock.Anything).Return(nil, errRefused).Once()

	loaded, ok := loadAlbums(lib)(t.Context()).(albumsMsg)
	require.True(t, ok)
	require.NoError(t, loaded.err)
	assert.Equal(t, albums, loaded.albums)

	failed, ok := loadAlbums(lib)(t.Context()).(albumsMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.err, errRefused)
	assert.Nil(t, failed.albums)
}

// TestAlbumItems covers an album's tracks becoming local queue items, in order and with their
// metadata, and a library failure being wrapped.
func TestAlbumItems(t *testing.T) {
	t.Parallel()

	album := designAlbums()[2]
	tracks := []library.Track{testTrack("/m/1.flac", "La femme d'argent"), testTrack("/m/2.flac", "Sexy Boy")}

	lib := mocks.NewMockLibrary(t)
	lib.EXPECT().AlbumTracks(mock.Anything, int64(0), "Air", "Moon Safari").Return(tracks, nil).Once()

	items, err := albumItems(t.Context(), lib, &album)
	require.NoError(t, err)
	assert.Equal(t, []playback.Item{
		{
			Source: local.Name, Ref: "/m/1.flac", Title: "La femme d'argent", Artist: "Air",
			Album: "Moon Safari", Year: 1998, Duration: mmss(4, 0),
		},
		{
			Source: local.Name, Ref: "/m/2.flac", Title: "Sexy Boy", Artist: "Air",
			Album: "Moon Safari", Year: 1998, Duration: mmss(4, 0),
		},
	}, items)

	lib.EXPECT().AlbumTracks(mock.Anything, int64(0), "Air", "Moon Safari").Return(nil, errRefused).Once()

	_, err = albumItems(t.Context(), lib, &album)
	require.ErrorIs(t, err, errRefused)
}
