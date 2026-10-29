// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainztest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Fake is a ListenBrainz API that knows one user and that user's token.
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// token is the token the fake accepts.
	token string
	// user is the name of the token's account.
	user string
	// submissions holds what was submitted, in order.
	submissions []Submission
	// failures holds the statuses the next submissions answer with, in order.
	failures []int
	// mu guards submissions and failures.
	mu sync.Mutex
}

// Submission is one submit-listens call the fake received.
type Submission struct {
	// Type is the listen type: playing_now, single or import.
	Type string
	// Listens lists the listens, in order.
	Listens []Listen
}

// Listen is one listen of a submission.
type Listen struct {
	// Artist is the artist name.
	Artist string
	// Title is the track name.
	Title string
	// Album is the release name, or "".
	Album string
	// Player is the media player named in the additional info.
	Player string
	// At is the listened_at time in Unix seconds, or 0 when left out.
	At int64
	// LengthMS is the duration_ms in the additional info, or 0 when left out.
	LengthMS int64
}

// wireSubmission is the body of a submit-listens call.
type wireSubmission struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ListenType string `json:"listen_type"`
	// Payload lists the listens.
	Payload []wireListen `json:"payload"`
}

// wireListen is one listen of a submission.
type wireListen struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	TrackMetadata wireTrack `json:"track_metadata"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ListenedAt int64 `json:"listened_at"`
}

// wireTrack describes the track of a listen.
type wireTrack struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ArtistName string `json:"artist_name"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	TrackName string `json:"track_name"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	ReleaseName string `json:"release_name"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	AdditionalInfo wireInfo `json:"additional_info"`
}

// wireInfo is a listen's additional info.
type wireInfo struct {
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	MediaPlayer string `json:"media_player"`
	//nolint:tagliatelle // The ListenBrainz wire format names it so.
	DurationMS int64 `json:"duration_ms"`
}

// handlerTransport answers requests with a handler, in memory.
type handlerTransport struct {
	// handler answers the requests.
	handler http.Handler
}

// New starts a fake that accepts token for user, closed when the test ends.
//
// Parameters:
//   - tb: the test.
//   - token: the token the fake accepts.
//   - user: the name of the token's account.
//
// Returns:
//   - *Fake: the fake.
func New(tb testing.TB, token, user string) *Fake {
	tb.Helper()

	fake := &Fake{server: nil, token: token, user: user, submissions: nil, failures: nil, mu: sync.Mutex{}}

	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	tb.Cleanup(fake.server.Close)

	return fake
}

// Client returns an HTTP client that hands each request straight to the fake, in memory. Tests
// in a synctest bubble use it, because time there stands still while a goroutine waits on a
// network connection.
//
// Returns:
//   - *[http.Client]: the client.
func (f *Fake) Client() *http.Client {
	return &http.Client{Transport: handlerTransport{handler: http.HandlerFunc(f.serve)}}
}

// Fail makes the next submissions answer with statuses, one each, in order, and record nothing.
//
// Parameters:
//   - statuses: the HTTP statuses, such as 503.
func (f *Fake) Fail(statuses ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failures = append(f.failures, statuses...)
}

// Submissions returns what was submitted so far, in order.
//
// Returns:
//   - []Submission: the submissions.
func (f *Fake) Submissions() []Submission {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]Submission(nil), f.submissions...)
}

// URL returns the fake's API root.
//
// Returns:
//   - string: the address.
func (f *Fake) URL() string {
	return f.server.URL
}

// serve answers one request. It answers 401 without the token in the Authorization header or
// with it in the URL. Otherwise it serves validate-token and submit-listens.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serve(resp http.ResponseWriter, req *http.Request) {
	resp.Header().Set("Content-Type", "application/json")

	if strings.Contains(req.URL.String(), f.token) {
		http.Error(resp, `{"code":400,"error":"the token belongs in a header"}`, http.StatusBadRequest)

		return
	}

	authorized := req.Header.Get("Authorization") == "Token "+f.token

	switch {
	case req.URL.Path == "/1/validate-token" && req.Method == http.MethodGet:
		if !authorized {
			reply(resp, `{"code":200,"message":"Token invalid.","valid":false}`)

			return
		}

		reply(resp, fmt.Sprintf(`{"code":200,"message":"Token valid.","valid":true,"user_name":%q}`, f.user))
	case req.URL.Path == "/1/submit-listens" && req.Method == http.MethodPost:
		if !authorized {
			http.Error(resp, `{"code":401,"error":"Invalid authorization token."}`, http.StatusUnauthorized)

			return
		}

		f.submit(resp, req)
	default:
		http.NotFound(resp, req)
	}
}

// submit records one submission, or answers with the next failure.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) submit(resp http.ResponseWriter, req *http.Request) {
	var body wireSubmission

	err := json.NewDecoder(req.Body).Decode(&body)
	if err != nil || len(body.Payload) == 0 {
		http.Error(resp, `{"code":400,"error":"bad JSON"}`, http.StatusBadRequest)

		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.failures) > 0 {
		status := f.failures[0]

		f.failures = f.failures[1:]

		http.Error(resp, `{"code":0,"error":"failing"}`, status)

		return
	}

	got := Submission{Type: body.ListenType, Listens: make([]Listen, 0, len(body.Payload))}

	for i := range body.Payload {
		meta := &body.Payload[i].TrackMetadata

		got.Listens = append(got.Listens, Listen{
			Artist: meta.ArtistName, Title: meta.TrackName, Album: meta.ReleaseName,
			Player: meta.AdditionalInfo.MediaPlayer, At: body.Payload[i].ListenedAt,
			LengthMS: meta.AdditionalInfo.DurationMS,
		})
	}

	f.submissions = append(f.submissions, got)

	reply(resp, `{"status":"ok"}`)
}

// reply writes a body.
//
// Parameters:
//   - resp: the response.
//   - body: the body.
func reply(resp http.ResponseWriter, body string) {
	_, _ = io.WriteString(resp, body) //nolint:errcheck // The client side of the test reports a failed write.
}

// RoundTrip answers one request with the handler.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the handler's response.
//   - error: always nil.
func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	served := req.Clone(req.Context())
	if served.Body == nil {
		served.Body = http.NoBody
	}

	recorder := httptest.NewRecorder()
	t.handler.ServeHTTP(recorder, served)

	resp := recorder.Result()

	resp.Request = req

	return resp, nil
}
