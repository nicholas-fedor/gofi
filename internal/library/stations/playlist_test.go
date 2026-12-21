// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReadM3U covers reading an M3U playlist:
//   - names from #EXTINF lines.
//   - names made from URLs.
//   - a URL that leaves no name and names itself.
//   - comments, a byte order mark, duplicates, and lines that are not stream URLs.
func TestReadM3U(t *testing.T) {
	t.Parallel()

	playlist := "\xef\xbb\xbf#EXTM3U\n" +
		"#EXTINF:-1,SomaFM: Groove Salad\n" +
		"https://ice.somafm.com/groovesalad-128-mp3\n" +
		"\n# a comment\n" +
		"http://radio.example/jazz.mp3\n" +
		"https://ice.somafm.com/groovesalad-128-mp3\n" +
		"/local/file.mp3\n" +
		"http://radio.example/.\n"

	entries, err := ReadPlaylist(strings.NewReader(playlist))
	require.NoError(t, err)
	assert.Equal(t, []Entry{
		{Name: "SomaFM: Groove Salad", URL: "https://ice.somafm.com/groovesalad-128-mp3"},
		{Name: "jazz", URL: "http://radio.example/jazz.mp3"},
		{Name: "http://radio.example/.", URL: "http://radio.example/."},
	}, entries)
}

// TestReadPLS covers pairing files with titles in number order, in any key case.
func TestReadPLS(t *testing.T) {
	t.Parallel()

	playlist := "[playlist]\nNumberOfEntries=2\n" +
		"File2=http://radio.example/two\nTitle2=Two\n" +
		"file1=http://radio.example/one\ntitle1=One\n" +
		"Length1=-1\nVersion=2\n"

	entries, err := ReadPlaylist(strings.NewReader(playlist))
	require.NoError(t, err)
	assert.Equal(t, []Entry{
		{Name: "One", URL: "http://radio.example/one"},
		{Name: "Two", URL: "http://radio.example/two"},
	}, entries)
}

// TestReadPlaylistFailures covers a playlist without streams, a long name being cut, and a read
// failure.
func TestReadPlaylistFailures(t *testing.T) {
	t.Parallel()

	_, err := ReadPlaylist(strings.NewReader("#EXTM3U\n/local/file.mp3\n"))
	require.ErrorIs(t, err, ErrNoEntries)

	long := "#EXTINF:-1," + strings.Repeat("é", maxName+20) + "\nhttp://radio.example/a\n"

	entries, err := ReadPlaylist(strings.NewReader(long))
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("é", maxName), entries[0].Name, "a long name keeps whole characters")

	_, err = ReadPlaylist(iotest.ErrReader(iotest.ErrTimeout))
	require.ErrorIs(t, err, iotest.ErrTimeout)
}

// TestAddAll covers a playlist added in order, with the names a station has already left out. It
// also covers a bad URL stopping the import, with the stations before it kept.
func TestAddAll(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)

	tally, err := NewLibrary(db).ImportStations(ctx, []Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
		{Name: "FIP", URL: "https://icecast.radiofrance.fr/fip-midfi.mp3"},
	})
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 2, Skipped: 1}, tally)

	tally, err = NewLibrary(db).ImportStations(ctx, []Entry{
		{Name: "Secret Agent", URL: "https://ice.somafm.com/secretagent-128-mp3"},
		{Name: "Bad", URL: "ftp://example.com/stream"},
		{Name: "Never", URL: "https://example.com/never"},
	})
	require.ErrorIs(t, err, errBadURL)
	assert.Equal(t, Tally{Added: 1, Skipped: 0}, tally)

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 4, "the stations before the failure stay")
}
