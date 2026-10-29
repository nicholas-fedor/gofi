// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory/directorytest"
)

// TestSearchParameters covers what a search sends:
//   - each criterion it was given and no other.
//   - the sort and the page.
//   - hiding broken stations.
func TestSearchParameters(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	client := newClient(t, fake.URL())

	_, err := client.Search(t.Context(), &Query{
		Name: " paradise ", Tag: "eclectic", Country: "", CountryCode: "US", Language: "english", Codec: "FLAC",
		Order: OrderVotes, BitrateMin: 320, Limit: 25, Offset: 5, Reverse: true,
	})
	require.NoError(t, err)

	_, err = client.Search(t.Context(), &Query{Country: "France"})
	require.NoError(t, err)

	requests := fake.Requests()
	require.Len(t, requests, 2)
	assert.Equal(t, "/json/stations/search", requests[0].Path)
	assert.Equal(t, url.Values{
		"name": {"paradise"}, "tag": {"eclectic"}, "countrycode": {"US"}, "language": {"english"},
		"codec": {"FLAC"}, "order": {"votes"}, "bitrateMin": {"320"}, "limit": {"25"}, "offset": {"5"},
		"reverse": {"true"}, "hidebroken": {"true"},
	}, requests[0].Query)
	assert.Equal(t, url.Values{"country": {"France"}, "hidebroken": {"true"}}, requests[1].Query)
}

// TestSearchDecoding covers what a search returns:
//   - every field of a station, with its tags split.
//   - the resolved stream URL, preferred.
//   - the URL it was added with, used when none is resolved.
//   - the HLS flag.
//   - broken stations, left out.
func TestSearchDecoding(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	client := newClient(t, fake.URL())

	found, err := client.Search(t.Context(), &Query{Order: OrderName})
	require.NoError(t, err)
	require.Len(t, found, 4, "the broken station is hidden")

	names := make([]string, 0, len(found))
	for i := range found {
		names = append(names, found[i].Name)
	}

	assert.Equal(t, []string{"Arte Radio", "FIP", "Radio Paradise FLAC", "SomaFM Groove Salad"}, names)

	groove := found[3]
	assert.Equal(t, Station{
		UUID: directorytest.GrooveSalad, Name: "SomaFM Groove Salad", URL: "https://somafm.com/groovesalad.pls",
		ResolvedURL: "https://ice.somafm.com/groovesalad-128-mp3", Homepage: "https://somafm.com/groovesalad/",
		Favicon: "", CountryCode: "US", Codec: "MP3", Tags: []string{"ambient", "chillout", "downtempo"},
		Languages: []string{"english"}, Bitrate: 128, Votes: 9000, ClickCount: 300, HLS: false, LastCheckOK: true,
	}, groove)
	assert.Equal(t, "https://ice.somafm.com/groovesalad-128-mp3", groove.StreamURL())
	assert.Equal(t, "https://icecast.radiofrance.fr/fip-hifi.aac", found[1].StreamURL())
	assert.True(t, found[0].HLS)
}

// TestTopLists covers the stations started most and voted most, most first. The limit holds,
// and broken stations are hidden.
func TestTopLists(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	client := newClient(t, fake.URL())

	clicked, err := client.TopClicked(t.Context(), 2)
	require.NoError(t, err)
	require.Len(t, clicked, 2)
	assert.Equal(t, directorytest.FIP, clicked[0].UUID)
	assert.Equal(t, directorytest.GrooveSalad, clicked[1].UUID)

	voted, err := client.TopVoted(t.Context(), 0)
	require.NoError(t, err)
	require.Len(t, voted, 4)
	assert.Equal(t, directorytest.GrooveSalad, voted[0].UUID)

	requests := fake.Requests()
	assert.Equal(t, "/json/stations/topclick", requests[0].Path)
	assert.Equal(t, url.Values{"limit": {"2"}, "hidebroken": {"true"}}, requests[0].Query)
	assert.Equal(t, "/json/stations/topvote", requests[1].Path)
	assert.Equal(t, url.Values{"hidebroken": {"true"}}, requests[1].Query)
}

// TestStationByID covers looking a station up:
//   - by its UUID in any case, a broken station too.
//   - by a UUID the directory does not list.
//   - by an ID that is not a UUID, which sends no request.
func TestStationByID(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	client := newClient(t, fake.URL())

	fip, err := client.Station(t.Context(), " "+strings.ToUpper(directorytest.FIP)+" ")
	require.NoError(t, err)
	assert.Equal(t, "FIP", fip.Name)
	assert.Equal(t, url.Values{"uuids": {directorytest.FIP}}, fake.Requests()[0].Query)

	silent, err := client.Station(t.Context(), directorytest.Silent)
	require.NoError(t, err)
	assert.False(t, silent.LastCheckOK)

	_, err = client.Station(t.Context(), "00000000-0000-4000-8000-000000000000")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.Station(t.Context(), "56f6bfc1")
	require.ErrorIs(t, err, ErrBadID)
	assert.Len(t, fake.Requests(), 3, "an ID that is not a UUID sends no request")
}

// TestClick covers a click reaching the directory once per call. It also covers an ID that is
// not a UUID, which sends nothing, and a station the directory does not know.
func TestClick(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	client := newClient(t, fake.URL())

	require.NoError(t, client.Click(t.Context(), directorytest.GrooveSalad))
	assert.Equal(t, 1, fake.Clicks(directorytest.GrooveSalad))
	assert.Equal(t, "/json/url/"+directorytest.GrooveSalad, fake.Requests()[0].Path)

	require.ErrorIs(t, client.Click(t.Context(), "groove"), ErrBadID)

	var status *StatusError

	require.ErrorAs(t, client.Click(t.Context(), "00000000-0000-4000-8000-000000000000"), &status)
	assert.Equal(t, http.StatusNotFound, status.Code)
	assert.Len(t, fake.Requests(), 2)
}

// TestValidID covers which IDs are station UUIDs.
func TestValidID(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"960e57c5-0601-11e8-ae97-52543be04c81":   true,
		"960E57C5-0601-11E8-AE97-52543BE04C81":   true,
		" 960e57c5-0601-11e8-ae97-52543be04c81 ": true,
		"960e57c5-0601-11e8-ae97-52543be04c8":    false,
		"960e57c5-0601-11e8-ae97-52543be04c8g":   false,
		"960e57c5x0601-11e8-ae97-52543be04c81":   false,
		"960e57c5-0601-11e8-ae97-52543be04c8-":   false,
		"../../../json/stations/topvote/1000000": false,
		"":                                       false,
	}

	for id, want := range tests {
		assert.Equal(t, want, ValidID(id), id)
	}
}
