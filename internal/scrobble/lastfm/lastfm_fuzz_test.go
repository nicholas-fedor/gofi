// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"errors"
	"net/http"
	"testing"
)

// maxFuzzBody is the largest answer the fuzz target reads. It is larger than every seed and
// small enough for a run to be fast.
const maxFuzzBody = 1 << 16

// FuzzDecodeScrobble feeds arbitrary bytes to the answer decoder as a track.scrobble answer.
//
// The answer comes with any HTTP status, as Last.fm or a proxy in front of it can send. The target
// then reads why each of a batch of scrobbles was ignored, in batches of up to the most one call
// takes. It checks that every failure is a Last.fm error, an outage or a malformed answer. It
// checks that a batch read without a failure has one code for each scrobble.
//
// The seed corpus holds:
//   - the answers of the fake Last.fm server for one scrobble and for several, with codes as
//     strings and numbers.
//   - Last.fm's own error.
//   - the bad answers of the unit tests.
func FuzzDecodeScrobble(f *testing.F) {
	for _, seed := range []struct {
		body   string
		status uint16
		batch  uint8
	}{
		{body: `{"scrobbles":{"scrobble":{"ignoredMessage":{"code":"0","#text":""}},` +
			`"@attr":{"accepted":1,"ignored":0}}}`, status: http.StatusOK, batch: 1},
		{body: `{"scrobbles":{"scrobble":[{"ignoredMessage":{"code":"0","#text":""}},` +
			`{"ignoredMessage":{"code":3,"#text":"Timestamp too old"}}]}}`, status: http.StatusOK, batch: 2},
		{body: `{"error":9,"message":"Invalid session key - Please re-authenticate"}`, status: http.StatusOK, batch: 1},
		{body: "<html>", status: http.StatusBadGateway, batch: 1},
		{body: "", status: http.StatusFound, batch: 1},
		{body: `{"scrobbles":{"scrobble":[]}}`, status: http.StatusOK, batch: 1},
		{body: `{"scrobbles":{"scrobble":{"ignoredMessage":{"code":"x"}}}}`, status: http.StatusOK, batch: 1},
		{body: `{"scrobbles":{"scrobble":" {"}}`, status: http.StatusOK, batch: 1},
	} {
		f.Add([]byte(seed.body), seed.status, seed.batch)
	}

	f.Fuzz(func(t *testing.T, data []byte, status uint16, batch uint8) {
		if len(data) > maxFuzzBody {
			return
		}

		want := int(batch)%maxScrobbles + 1

		var result scrobbleResult

		err := decode("track.scrobble", int(status), data, &result)
		if err != nil {
			checkFailure(t, err)

			return
		}

		codes, err := result.ignored(want)
		if err != nil {
			if !errors.Is(err, errBadResponse) {
				t.Fatalf("read the outcomes with %v", err)
			}

			return
		}

		if len(codes) != want {
			t.Fatalf("read %d codes for %d scrobbles", len(codes), want)
		}
	})
}

// checkFailure fails the test for an answer's failure that is not one decode returns.
//
// Parameters:
//   - t: the test.
//   - err: the failure.
func checkFailure(t *testing.T, err error) {
	t.Helper()

	_, sent := errors.AsType[*apiError](err)

	if !sent && !errors.Is(err, errUnavailable) && !errors.Is(err, errBadResponse) {
		t.Fatalf("failed with %v", err)
	}
}
