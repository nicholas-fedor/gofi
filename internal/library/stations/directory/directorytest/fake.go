// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directorytest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Fake is a radio-browser server that lists its stations, and counts the clicks and records the
// requests it is sent.
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// clicks counts the clicks by station UUID.
	clicks map[string]int
	// stations are the stations the fake lists.
	stations []Station
	// requests holds the requests, in order.
	requests []Request
	// failures holds the statuses the next requests answer with, in order.
	failures []int
	// mu guards clicks, requests and failures.
	mu sync.Mutex
}

// Station is a station the fake lists.
type Station struct {
	// UUID identifies the station, such as 960e57c5-0601-11e8-ae97-52543be04c81.
	UUID string
	// Name is the station's name.
	Name string
	// URL is the stream URL the station was added with.
	URL string
	// ResolvedURL is the stream URL with playlists and redirects followed.
	ResolvedURL string
	// Homepage is the station's web site.
	Homepage string
	// Tags lists the tags, joined by commas, such as ambient,chillout.
	Tags string
	// Country is the country's name, such as France.
	Country string
	// CountryCode is the country code, such as FR.
	CountryCode string
	// Language lists the languages, joined by commas, such as french.
	Language string
	// Codec is the stream's codec, such as MP3.
	Codec string
	// Bitrate is the stream's bitrate in kbps.
	Bitrate int
	// Votes counts the votes.
	Votes int
	// Clicks counts the plays of the last day.
	Clicks int
	// HLS reports whether the stream is sent over HLS.
	HLS bool
	// Broken reports whether the last check failed, which hides the station.
	Broken bool
}

// Request is a request the fake received.
type Request struct {
	// Path is the request's path, such as /json/stations/search.
	Path string
	// Query is the request's query.
	Query url.Values
	// UserAgent is the request's User-Agent.
	UserAgent string
}

// IDs of the stations [Stations] returns.
const (
	// GrooveSalad is the ID of Groove Salad, an ambient station from the US.
	GrooveSalad = "960e57c5-0601-11e8-ae97-52543be04c81"
	// FIP is the ID of FIP, an eclectic station from France.
	FIP = "56f6bfc1-0b2c-4c7f-a7b4-1d6b2a0c3e01"
	// Paradise is the ID of Radio Paradise, a lossless station.
	Paradise = "9a1c3e5f-7b9d-4f1e-8a2c-4e6f8a0b2c4d"
	// Arte is the ID of Arte Radio, which streams over HLS.
	Arte = "3b5d7f9a-1c3e-4f5a-9b7d-9f1a3c5e7b9d"
	// Silent is the ID of a station whose last check failed.
	Silent = "0f2e4d6c-8b0a-4c2e-9d4f-6a8c0e2f4a6b"
)

// Stations returns the stations a fake lists by default: Groove Salad, FIP, Radio Paradise,
// Arte Radio over HLS, and a broken station the directory hides.
//
// Returns:
//   - []Station: the stations.
//
//nolint:mnd // The bitrates and counts are the stations' own.
func Stations() []Station {
	return []Station{
		{
			UUID: GrooveSalad, Name: "SomaFM Groove Salad", URL: "https://somafm.com/groovesalad.pls",
			ResolvedURL: "https://ice.somafm.com/groovesalad-128-mp3", Homepage: "https://somafm.com/groovesalad/",
			Tags: "ambient,chillout,downtempo", Country: "The United States Of America", CountryCode: "US",
			Language: "english", Codec: "MP3", Bitrate: 128, Votes: 9000, Clicks: 300, HLS: false, Broken: false,
		},
		{
			UUID: FIP, Name: "FIP", URL: "https://icecast.radiofrance.fr/fip-hifi.aac", ResolvedURL: "",
			Homepage: "https://www.radiofrance.fr/fip", Tags: "jazz,eclectic,world", Country: "France",
			CountryCode: "FR", Language: "french", Codec: "AAC", Bitrate: 192, Votes: 7000, Clicks: 900,
			HLS: false, Broken: false,
		},
		{
			UUID: Paradise, Name: "Radio Paradise FLAC", URL: "https://stream.radioparadise.com/flac",
			ResolvedURL: "https://stream.radioparadise.com/flac", Homepage: "https://radioparadise.com",
			Tags: "eclectic,rock", Country: "The United States Of America", CountryCode: "US",
			Language: "english", Codec: "FLAC", Bitrate: 900, Votes: 5000, Clicks: 100, HLS: false, Broken: false,
		},
		{
			UUID: Arte, Name: "Arte Radio", URL: "https://arte.example/live.m3u8",
			ResolvedURL: "https://arte.example/live.m3u8", Homepage: "", Tags: "talk", Country: "France",
			CountryCode: "FR", Language: "french", Codec: "AAC", Bitrate: 64, Votes: 10, Clicks: 5, HLS: true,
			Broken: false,
		},
		{
			UUID: Silent, Name: "Silent Jazz", URL: "https://silent.example/jazz", ResolvedURL: "",
			Homepage: "", Tags: "jazz", Country: "Germany", CountryCode: "DE", Language: "german",
			Codec: "MP3", Bitrate: 128, Votes: 1, Clicks: 0, HLS: false, Broken: true,
		},
	}
}

// New starts a fake that lists stations, closed when the test ends.
//
// Parameters:
//   - tb: the test.
//   - stations: the stations, such as [Stations] returns.
//
// Returns:
//   - *Fake: the fake.
func New(tb testing.TB, stations []Station) *Fake {
	tb.Helper()

	fake := &Fake{
		server: nil, clicks: map[string]int{}, stations: slices.Clone(stations), requests: nil, failures: nil,
		mu: sync.Mutex{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /json/stations/search", fake.search)
	mux.HandleFunc("GET /json/stations/topclick", fake.top(func(s *Station) int { return s.Clicks }))
	mux.HandleFunc("GET /json/stations/topvote", fake.top(func(s *Station) int { return s.Votes }))
	mux.HandleFunc("GET /json/stations/byuuid", fake.byUUID)
	mux.HandleFunc("GET /json/url/{uuid}", fake.click)
	mux.HandleFunc("GET /json/tags", fake.counts(tagsOf))
	mux.HandleFunc("GET /json/countries", fake.counts(countriesOf))
	mux.HandleFunc("GET /json/languages", fake.counts(languagesOf))

	fake.server = httptest.NewServer(fake.record(mux))
	tb.Cleanup(fake.server.Close)

	return fake
}

// Clicks returns how many clicks the station with id was sent.
//
// Parameters:
//   - id: the station's UUID.
//
// Returns:
//   - int: the clicks.
func (f *Fake) Clicks(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.clicks[id]
}

// Close stops the fake, so a client finds it gone.
func (f *Fake) Close() {
	f.server.Close()
}

// Fail makes the next requests answer with statuses, one each, in order.
//
// Parameters:
//   - statuses: the HTTP statuses, such as 503.
func (f *Fake) Fail(statuses ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failures = append(f.failures, statuses...)
}

// Requests returns the requests received so far, in order.
//
// Returns:
//   - []Request: the requests.
func (f *Fake) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.requests)
}

// URL returns the fake's base URL, which a client uses as a server's.
//
// Returns:
//   - string: the base URL, such as http://127.0.0.1:41234.
func (f *Fake) URL() string {
	return f.server.URL
}

// byUUID answers a lookup of stations by UUID, broken ones too.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) byUUID(resp http.ResponseWriter, req *http.Request) {
	ids := strings.Split(req.URL.Query().Get("uuids"), ",")

	var found []Station

	for _, station := range f.stations {
		if slices.Contains(ids, station.UUID) {
			found = append(found, station)
		}
	}

	writeStations(resp, found)
}

// click counts a click on a station the fake lists, as radio-browser does when a client starts
// one, and answers with the station's stream URL.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) click(resp http.ResponseWriter, req *http.Request) {
	id := req.PathValue("uuid")

	i := slices.IndexFunc(f.stations, func(station Station) bool { return station.UUID == id })
	if i < 0 {
		http.NotFound(resp, req)

		return
	}

	f.count(id)

	writeJSON(resp, map[string]string{
		"ok": "true", "message": "retrieved station url", "stationuuid": id, "name": f.stations[i].Name,
		"url": f.stations[i].ResolvedURL,
	})
}

// count counts a click on the station with id.
//
// Parameters:
//   - id: the station's UUID.
func (f *Fake) count(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.clicks[id]++
}

// next records a request and takes the failure it answers with.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - int: the HTTP status to answer with, or 0 to answer the request.
func (f *Fake) next(req *http.Request) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.requests = append(f.requests, Request{
		Path: req.URL.Path, Query: req.URL.Query(), UserAgent: req.Header.Get("User-Agent"),
	})

	if len(f.failures) == 0 {
		return 0
	}

	status := f.failures[0]

	f.failures = f.failures[1:]

	return status
}

// record records each request, and answers it with the next failure when one is set.
//
// Parameters:
//   - next: answers the request otherwise.
//
// Returns:
//   - [http.Handler]: the handler.
func (f *Fake) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		status := f.next(req)
		if status != 0 {
			http.Error(resp, http.StatusText(status), status)

			return
		}

		next.ServeHTTP(resp, req)
	})
}

// writeJSON writes value as a JSON answer.
//
// Parameters:
//   - resp: the response.
//   - value: the answer.
func writeJSON(resp http.ResponseWriter, value any) {
	resp.Header().Set("Content-Type", "application/json")

	_ = json.NewEncoder(resp).Encode(value) //nolint:errcheck,errchkjson // A failed write leaves the client to fail.
}
