// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// TestBrowseStations covers the Browse board's listing: BrowseTotal stations, NTS Radio 1 under
// the board's cursor, and a stream over HLS whose codec the directory does not know.
func TestBrowseStations(t *testing.T) {
	t.Parallel()

	found := BrowseStations()
	require.Len(t, found, BrowseTotal)
	assert.Equal(t, "NTS Radio 1", found[BrowseCursor].Name)
	assert.True(t, found[5].HLS)
	assert.Equal(t, []string{BrowseTag}, found[BrowseTotal-1].Tags)
}

// TestDirectory covers the fake directory serving its stations a page at a time and recording
// the queries. It also covers the directory answering its lists and counting them, and failing as
// it is told to.
func TestDirectory(t *testing.T) {
	t.Parallel()

	dir := NewDirectory(BrowseStations())
	dir.TagList = []directory.Count{{Name: BrowseTag, Code: "", Stations: 1}}
	dir.CountryList = []directory.Count{{Name: "France", Code: "FR", Stations: 2}}
	dir.LanguageList = []directory.Count{{Name: "french", Code: "fr", Stations: 3}}

	page, err := dir.Search(t.Context(), &directory.Query{Limit: 100, Offset: 200})
	require.NoError(t, err)
	assert.Len(t, page, BrowseTotal-200)
	assert.Len(t, dir.Asked(), 1)

	tags, err := dir.Tags(t.Context())
	require.NoError(t, err)
	assert.Equal(t, dir.TagList, tags)

	countries, err := dir.Countries(t.Context())
	require.NoError(t, err)
	assert.Equal(t, dir.CountryList, countries)

	languages, err := dir.Languages(t.Context())
	require.NoError(t, err)
	assert.Equal(t, dir.LanguageList, languages)
	assert.Equal(t, 3, dir.Lists())

	dir.Err, dir.ListErr = errTest, errTest

	_, err = dir.Search(t.Context(), &directory.Query{Limit: 1})
	require.ErrorIs(t, err, errTest)

	_, err = dir.Tags(t.Context())
	require.ErrorIs(t, err, errTest)
}

// TestNoter covers the fake noter recording each play it is told of, in order.
func TestNoter(t *testing.T) {
	t.Parallel()

	noter := NewNoter()
	noter.Note("https://a.example/", "1")
	noter.Note("https://b.example/", "2")

	assert.Equal(t, []string{"https://a.example/=1", "https://b.example/=2"}, noter.Notes())
}
