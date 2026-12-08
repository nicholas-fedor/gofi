// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/directorytest"
)

// TestLists covers the tags, countries and languages of the working stations, most stations
// first. Each list is asked for once and kept. Copies are handed out, so a caller cannot change
// what is kept.
func TestLists(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	client := newClient(t, fake.URL())

	tags, err := client.Tags(t.Context())
	require.NoError(t, err)
	require.NotEmpty(t, tags)
	assert.Equal(t, Count{Name: "eclectic", Code: "", Stations: 2}, tags[0])
	assert.NotContains(t, tags, Count{Name: "jazz", Code: "", Stations: 2}, "the broken station is not counted")

	countries, err := client.Countries(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []Count{
		{Name: "France", Code: "FR", Stations: 2},
		{Name: "The United States Of America", Code: "US", Stations: 2},
	}, countries)

	languages, err := client.Languages(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []Count{
		{Name: "english", Code: "", Stations: 2}, {Name: "french", Code: "", Stations: 2},
	}, languages)

	tags[0].Name = "changed"

	again, err := client.Tags(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "eclectic", again[0].Name, "the kept list is a copy")

	_, err = client.Countries(t.Context())
	require.NoError(t, err)

	requests := fake.Requests()
	require.Len(t, requests, 3, "each list is asked for once")
	assert.Equal(t, []string{"/json/tags", "/json/countries", "/json/languages"},
		[]string{requests[0].Path, requests[1].Path, requests[2].Path})
	assert.Equal(t, url.Values{
		"order": {"stationcount"}, "reverse": {"true"}, "hidebroken": {"true"}, "limit": {"1000"},
	}, requests[0].Query)
}

// TestListsSkipEmpty covers the list leaving out an entry with an empty name and an entry whose
// station count is 0.
func TestListsSkipEmpty(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"name": "jazz", "stationcount": 3}, {"name": "", "stationcount": 9},
			{"name": "dead", "stationcount": "0"}]`))
	}))
	t.Cleanup(server.Close)

	tags, err := newClient(t, server.URL).Tags(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []Count{{Name: "jazz", Code: "", Stations: 3}}, tags)
}

// TestListsFailure covers a list that cannot be fetched naming itself. The list is asked for
// again on the next call.
func TestListsFailure(t *testing.T) {
	t.Parallel()

	fake := directorytest.New(t, directorytest.Stations())
	fake.Fail(http.StatusInternalServerError)

	client := newClient(t, fake.URL())

	_, err := client.Languages(t.Context())
	require.ErrorIs(t, err, errUnavailable)
	assert.Contains(t, err.Error(), "list languages")

	languages, err := client.Languages(t.Context())
	require.NoError(t, err)
	assert.Len(t, languages, 2)
}
