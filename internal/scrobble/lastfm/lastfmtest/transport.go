// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

import (
	"net/http"
	"net/http/httptest"
)

// handlerTransport answers requests with a handler, in memory.
type handlerTransport struct {
	// handler answers the requests.
	handler http.Handler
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
