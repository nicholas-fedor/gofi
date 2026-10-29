// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directorytest

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// get asks the fake for path and decodes its JSON answer.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - path: the path and query.
//
// Returns:
//   - int: the HTTP status.
//   - []map[string]any: the answer, or nil when it is not a JSON list.
func get(t *testing.T, fake *Fake, path string) (int, []map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL()+path, http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	var body []map[string]any

	// An answer that is not a list stays nil.
	_ = json.NewDecoder(resp.Body).Decode(&body)

	return resp.StatusCode, body
}

// names returns the name of each entry of an answer.
//
// Parameters:
//   - body: the answer.
//
// Returns:
//   - []string: the names, in order.
func names(body []map[string]any) []string {
	found := make([]string, 0, len(body))
	for _, entry := range body {
		name, _ := entry["name"].(string)
		found = append(found, name)
	}

	return found
}

// TestSearch covers a search:
//   - each criterion.
//   - the sorts and reversing.
//   - paging.
//   - broken stations, hidden only when asked.
func TestSearch(t *testing.T) {
	t.Parallel()

	fake := New(t, Stations())

	tests := map[string][]string{
		"?tag=ECLECTIC":                     {"FIP", "Radio Paradise FLAC"},
		"?countrycode=us":                   {"Radio Paradise FLAC", "SomaFM Groove Salad"},
		"?country=fran&language=french":     {"Arte Radio", "FIP"},
		"?codec=mp3&hidebroken=true":        {"SomaFM Groove Salad"},
		"?codec=mp3":                        {"Silent Jazz", "SomaFM Groove Salad"},
		"?bitrateMin=192":                   {"FIP", "Radio Paradise FLAC"},
		"?name=radio&order=votes":           {"Arte Radio", "Radio Paradise FLAC"},
		"?order=clickcount&reverse=true":    {"FIP", "SomaFM Groove Salad", "Radio Paradise FLAC", "Arte Radio", "Silent Jazz"},
		"?order=name&offset=1&limit=2":      {"FIP", "Radio Paradise FLAC"},
		"?order=name&offset=9":              {},
		"?hidebroken=true&limit=0&tag=jazz": {},
	}

	for query, want := range tests {
		status, body := get(t, fake, "/json/stations/search"+query)
		assert.Equal(t, http.StatusOK, status, query)
		assert.Equal(t, want, names(body), query)
	}
}

// TestTopAndLookups covers the top lists, the lookup by UUID, and the station fields as
// radio-browser sends them.
func TestTopAndLookups(t *testing.T) {
	t.Parallel()

	fake := New(t, Stations())

	_, voted := get(t, fake, "/json/stations/topvote?limit=1")
	assert.Equal(t, []string{"SomaFM Groove Salad"}, names(voted))

	_, clicked := get(t, fake, "/json/stations/topclick?hidebroken=true")
	assert.Equal(t, []string{"FIP", "SomaFM Groove Salad", "Radio Paradise FLAC", "Arte Radio"}, names(clicked))

	_, found := get(t, fake, "/json/stations/byuuid?uuids="+Arte+","+Silent)
	require.Len(t, found, 2)
	assert.InDelta(t, 1, found[0]["hls"], 0)
	assert.InDelta(t, 0, found[1]["lastcheckok"], 0)
	assert.Equal(t, Silent, found[1]["stationuuid"])
}

// TestCounts covers the tags, countries and languages with their counts as strings, sorted and
// limited as asked.
func TestCounts(t *testing.T) {
	t.Parallel()

	fake := New(t, Stations())

	_, tags := get(t, fake, "/json/tags?order=stationcount&reverse=true&limit=2&hidebroken=true")
	require.Len(t, tags, 2)
	assert.Equal(t, map[string]any{"name": "eclectic", "stationcount": "2"}, tags[0])

	_, countries := get(t, fake, "/json/countries")
	assert.Equal(t, []string{"France", "Germany", "The United States Of America"}, names(countries))
	assert.Equal(t, "DE", countries[1]["iso_3166_1"])

	_, languages := get(t, fake, "/json/languages?hidebroken=true")
	assert.Equal(t, []string{"english", "french"}, names(languages))
}

// TestClicksAndFailures covers these:
//   - clicks counted by station.
//   - a click on a station the fake does not list.
//   - the failures set to come.
//   - the requests recorded.
//   - a closed fake.
func TestClicksAndFailures(t *testing.T) {
	t.Parallel()

	fake := New(t, Stations())

	status, _ := get(t, fake, "/json/url/"+FIP)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, 1, fake.Clicks(FIP))
	assert.Zero(t, fake.Clicks(GrooveSalad))

	status, _ = get(t, fake, "/json/url/00000000-0000-4000-8000-000000000000")
	assert.Equal(t, http.StatusNotFound, status)

	fake.Fail(http.StatusServiceUnavailable, http.StatusTooManyRequests)

	status, _ = get(t, fake, "/json/url/"+FIP)
	assert.Equal(t, http.StatusServiceUnavailable, status)

	status, _ = get(t, fake, "/json/url/"+FIP)
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, 1, fake.Clicks(FIP), "a failed request counts no click")

	requests := fake.Requests()
	require.Len(t, requests, 4)
	assert.Equal(t, "/json/url/"+FIP, requests[0].Path)
	assert.Contains(t, requests[0].UserAgent, "Go-http-client")

	fake.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL()+"/json/tags", http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}

	require.Error(t, err, "a closed fake answers nothing")
}
