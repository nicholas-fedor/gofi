// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// maxFuzzBody is the largest response body the fuzz target reads. Every seed fits in it, and
// the bound makes each run fast.
const maxFuzzBody = 1 << 16

// FuzzDecode feeds arbitrary bytes to the response decoder. It checks that a failure is an [*APIError], wraps
// the failure for a response that is not Subsonic JSON, or is [io.ErrUnexpectedEOF] for one that ends before its
// JSON does. A decoded response must have the ok status.
//
// The seed corpus holds the search3, getAlbumList2, getArtists, getAlbum, and getPlaylist answers
// of the unit tests. It also holds a failed answer and replay gain values past their limits. Last,
// it holds answers whose album or playlist is missing, and an answer cut in half.
func FuzzDecode(f *testing.F) {
	for _, seed := range []string{
		everyKind, pageOfTwo, pageOfOne, threeGroups,
		`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong username or password"}}}`,
		`{"subsonic-response":{"status":"ok","album":{"id":"al1","name":"Mezzanine","song":[
			{"id":"s1","title":"Angel","replayGain":{"trackGain":-7.1,"albumGain":99,"trackPeak":0,
			 "albumPeak":1e308},"bitRate":-5,"contentType":"audio/x-flac; q=1"},{"title":"no id"}]}}}`,
		`{"subsonic-response":{"status":"ok","album":{"song":[{"id":"s1"}]}}}`,
		`{"subsonic-response":{"status":"ok","playlists":{"playlist":[{"id":"pl1","name":"Night",` +
			`"owner":"nick","songCount":5,"duration":240,"coverArt":"pl-pl1"}]}}}`,
		`{"subsonic-response":{"status":"ok","playlist":{"id":"pl1","entry":[{"id":"s1","duration":-1}]}}}`,
		`{"subsonic-response":{"status":"ok","playlist":{"entry":[]}}}`,
		`{"subsonic-response":{"status":"ok","artists":{"index":[{"name":"A"},{"name":"B","artist":[]}]}}}`,
		`[[[[[[[[[[]]]]]]]]]]`,
		halfReply,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		resp, err := decodeResponse(bytes.NewReader(data), "fuzz")
		if err != nil {
			_, sent := errors.AsType[*APIError](err)
			if !sent && !errors.Is(err, errBadResponse) && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("failed as neither an API error, a bad response, nor a cut one: %v", err)
			}

			return
		}

		if resp.Status != statusOK {
			t.Fatalf("decoded a response whose status is %q", resp.Status)
		}
	})
}
