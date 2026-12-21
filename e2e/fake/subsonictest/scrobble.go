// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// Scrobble is one scrobble call a fake Subsonic server heard.
type Scrobble struct {
	// At is when the play started, for a submission.
	At time.Time
	// ID is the song ID.
	ID string
	// Submission reports whether the call counts a play. A call that does not count one reports
	// the song as playing now.
	Submission bool
}

// Scrobbles returns the scrobble calls the server heard.
//
// Returns:
//   - []Scrobble: the calls, in order.
func (s *Fake) Scrobbles() []Scrobble {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.scrobbles)
}

// scrobble answers a scrobble call and records it. A call for a song the server does not hold is
// not found.
//
// Parameters:
//   - resp: the response.
//   - query: the request's query, with the song's id, submission, and time in milliseconds.
func (s *Fake) scrobble(resp http.ResponseWriter, query url.Values) {
	_, _, found := s.songIndex(query.Get("id"))
	if !found {
		writeSubsonic(resp, failed(codeNotFound, "Song not found"))

		return
	}

	heard := Scrobble{At: time.Time{}, ID: query.Get("id"), Submission: query.Get("submission") != "false"}

	millis, err := strconv.ParseInt(query.Get("time"), 10, 64)
	if err == nil {
		heard.At = time.UnixMilli(millis)
	}

	s.mu.Lock()

	s.scrobbles = append(s.scrobbles, heard)
	s.mu.Unlock()

	writeSubsonic(resp, ok(nil))
}
