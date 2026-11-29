// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpxtest

import (
	"net/http"
	"net/http/httptest"
)

// Transport is an [http.RoundTripper] that serves each request with a handler, in memory.
//
// Tests in a synctest bubble use it, because time there stands still while a goroutine waits
// on a network connection. The handler gets a copy of the request whose body is never nil, as
// a server's handler does. The response holds the handler's status, headers and body, and
// names the request it answers.
type Transport struct {
	// Handler serves the requests.
	Handler http.Handler
}

var _ http.RoundTripper = Transport{}

// RoundTrip serves one request with the handler and closes the request's body.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the handler's response.
//   - error: always nil.
func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	served := req.Clone(req.Context())
	if served.Body == nil {
		served.Body = http.NoBody
	}

	recorder := httptest.NewRecorder()
	t.Handler.ServeHTTP(recorder, served)

	_ = served.Body.Close()

	resp := recorder.Result()

	resp.Request = req

	return resp, nil
}
