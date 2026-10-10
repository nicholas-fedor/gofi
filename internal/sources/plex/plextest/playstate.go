// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
)

// Reports returns the play reports the server received, in order: each one's path, a question
// mark and its query, such as /:/scrobble?identifier=com.plexapp.plugins.library&key=330.
//
// Returns:
//   - []string: the reports.
func (f *Fake) Reports() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.reports...)
}

// report records a timeline or scrobble report and answers it, or answers 404 for an item the
// library does not have. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) report(resp http.ResponseWriter, req *http.Request) {
	f.reports = append(f.reports, req.URL.Path+"?"+req.URL.RawQuery)

	query := req.URL.Query()

	key := query.Get("ratingKey")
	if req.URL.Path == "/:/scrobble" {
		key = query.Get("key")
	}

	if _, ok := f.library.items[key]; !ok {
		http.NotFound(resp, req)

		return
	}

	reply(resp, "")
}

// serveRest answers the play reports, and hands every other request to the library. The
// caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serveRest(resp http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/:/timeline" || req.URL.Path == "/:/scrobble" {
		f.report(resp, req)

		return
	}

	f.library.serve(resp, req)
}
