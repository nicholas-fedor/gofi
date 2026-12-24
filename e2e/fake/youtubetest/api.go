// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtubetest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

// API answers the requests gofi sends YouTube's internal API, and records them.
type API struct {
	// server is the HTTP server, or nil while [Fake] answers through its own.
	server *httptest.Server
	// answer returns the answer to a request, or nil to refuse it.
	answer func(asked *Request) any
	// asked are the requests, in order.
	asked []Request
	// mu guards asked.
	mu sync.Mutex
}

// Request is a request gofi sent the API.
type Request struct {
	// Endpoint is the endpoint, such as search.
	Endpoint string `json:"-"`
	// Context has the sender.
	Context requestContext `json:"context"`
	// Query is the words of a search.
	Query string `json:"query"`
	// Params is a search's filter.
	Params string `json:"params"`
	// BrowseID is the page to read.
	BrowseID string `json:"browseId"`
	// Continuation asks for a later page.
	Continuation string `json:"continuation"`
	// VideoID is the video.
	VideoID string `json:"videoId"`
	// PlaylistID is the mix the video plays from.
	PlaylistID string `json:"playlistId"`
}

// requestContext has the sender of a request.
type requestContext struct {
	// Client is the app.
	Client requestApp `json:"client"`
}

// requestApp is the app that sends a request.
//
//nolint:tagliatelle // The names are YouTube's.
type requestApp struct {
	// Name is the app's name, such as WEB.
	Name string `json:"clientName"`
	// Visitor is the viewer's ID, or "".
	Visitor string `json:"visitorData"`
}

// The names in the API's requests, which select a test's answer.
const (
	// APIPath is the path of the API's endpoints.
	APIPath = "/youtubei/v1/"
	// EndpointBrowse reads a playlist.
	EndpointBrowse = "browse"
	// EndpointNext reads a mix.
	EndpointNext = "next"
	// EndpointPlayer reads a video.
	EndpointPlayer = "player"
	// EndpointSearch searches.
	EndpointSearch = "search"
	// endpointVisitor gives a viewer an ID.
	endpointVisitor = "visitor_id"
	// VideoSearch is the filter of a search for videos.
	VideoSearch = "EgIQAfABAQ=="
	// OpusApp is the app that gets a video's Opus files.
	OpusApp = "VISIONOS"
	// AACApp is the app that gets a video's AAC files.
	AACApp = "IOS_PRODUCER"
	// OpusType is the MIME type of an Opus format.
	OpusType = `audio/webm; codecs="opus"`
	// AACType is the MIME type of an AAC format.
	AACType = `audio/mp4; codecs="mp4a.40.2"`
)

var (
	// errOffline is what an [Offline] client returns for every request.
	errOffline = errors.New("the test reaches no network")
	// errNoYouTube is what a [Redirect] client returns for a request to YouTube itself.
	errNoYouTube = errors.New("the test does not reach YouTube itself")
)

// NewAPI serves the API until the test ends.
//
// Parameters:
//   - tb: the test.
//   - answer: returns the answer to a request, such as [PlayerPage]'s, or nil to refuse it with a 403.
//     Requests that arrive at once call it at once. A request for a visitor ID that it refuses gets
//     one.
//
// Returns:
//   - *API: the server.
func NewAPI(tb testing.TB, answer func(asked *Request) any) *API {
	tb.Helper()

	api := &API{server: nil, answer: answer, asked: nil, mu: sync.Mutex{}}

	api.server = httptest.NewServer(api)

	tb.Cleanup(api.server.Close)

	return api
}

// Offline returns a client without a network, which fails every request.
//
// Returns:
//   - *[http.Client]: the client.
func Offline() *http.Client {
	return &http.Client{Transport: httpxtest.RoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errOffline
	})}
}

// Redirect returns a client that sends every request to one server, whatever host the request names.
// The tests can then name YouTube's hosts and contact none of them.
//
// A request to YouTube's own site fails, so gofi turns to yt-dlp. One to the loopback address, such as
// an [API]'s, goes there.
//
// Parameters:
//   - tb: the test.
//   - server: the server, such as a [Media]'s.
//
// Returns:
//   - *[http.Client]: the client.
func Redirect(tb testing.TB, server *httptest.Server) *http.Client {
	tb.Helper()

	target, err := url.Parse(server.URL)
	require.NoError(tb, err)

	base := server.Client().Transport

	return &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Hostname() {
		case "www.youtube.com":
			return nil, errNoYouTube
		case target.Hostname():
			return base.RoundTrip(req)
		default:
		}

		sent := req.Clone(req.Context())

		sent.URL.Scheme, sent.URL.Host, sent.Host = target.Scheme, target.Host, ""

		return base.RoundTrip(sent)
	})}
}

// Requests returns the requests so far, in order.
//
// Returns:
//   - []Request: the requests, without those for a visitor ID.
func (a *API) Requests() []Request {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]Request(nil), a.asked...)
}

// ServeHTTP answers a request for an endpoint of the API.
//
// Parameters:
//   - resp: receives the answer, or the status 403 for a request the test refuses.
//   - req: the request. One that is no request of the API gets a 400.
func (a *API) ServeHTTP(resp http.ResponseWriter, req *http.Request) {
	var asked Request

	endpoint, ours := strings.CutPrefix(req.URL.Path, APIPath)

	err := json.NewDecoder(req.Body).Decode(&asked)
	if err != nil || !ours || req.Method != http.MethodPost {
		resp.WriteHeader(http.StatusBadRequest)

		return
	}

	asked.Endpoint = endpoint

	answer := a.answer(&asked)

	if endpoint == endpointVisitor && answer == nil {
		answer = map[string]any{"responseContext": map[string]any{"visitorData": "fake-visitor"}}
	}

	if endpoint != endpointVisitor {
		a.mu.Lock()

		a.asked = append(a.asked, asked)

		a.mu.Unlock()
	}

	if answer == nil {
		resp.WriteHeader(http.StatusForbidden)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	_ = json.NewEncoder(resp).Encode(answer) //nolint:errcheck,errchkjson // A broken answer fails gofi's read.
}

// URL returns the server's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41287.
func (a *API) URL() string {
	return a.server.URL
}
