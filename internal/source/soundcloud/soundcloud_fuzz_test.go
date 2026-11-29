// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"unicode/utf8"
)

// maxFuzzBody is the largest answer the fuzz targets read, which holds every seed and keeps each
// run fast.
const maxFuzzBody = 1 << 16

// FuzzDecodeListing feeds arbitrary bytes to the decoder of a listing page, as the API can send,
// both as tracks and as playlists. It decodes them as JSON, as the API reader does. Then it
// turns the entries into the source's tracks and playlists as a search does. It checks that:
//   - every track kept has a track URN as its ref and album ref.
//   - every playlist kept has a playlist URN.
//   - each kept entry's note is remembered.
//   - the artwork address of a note is stable under another resize.
//
// The seed corpus holds:
//   - a page of tracks with artwork, an uploader's avatar and every access level.
//   - a page of playlists.
//   - entries whose URNs name other kinds.
//   - answers that are not pages.
func FuzzDecodeListing(f *testing.F) {
	for _, seed := range []string{
		`{"collection":[{"urn":"soundcloud:tracks:1","title":"One","duration":201000,"access":"playable",
			"genre":"Ambient","release_year":2024,"artwork_url":"https://i1.sndcdn.com/artworks-1-large.jpg",
			"user":{"urn":"soundcloud:users:2","username":"nick","avatar_url":"https://i1.sndcdn.com/a-large.png"}},
			{"urn":"soundcloud:tracks:3","access":"preview","user":{"avatar_url":"https://x/a-t300x300.jpeg"}},
			{"urn":"soundcloud:tracks:4","access":"blocked","duration":-1},
			{"urn":"soundcloud:users:2"}],"next_href":"https://api.soundcloud.com/tracks?page=2"}`,
		`{"collection":[{"urn":"soundcloud:playlists:9","title":"Night","track_count":12,"duration":3600000,
			"artwork_url":"https://i1.sndcdn.com/artworks-9-original.png","user":{"username":"nick"}},
			{"urn":"soundcloud:playlists:x"}]}`,
		`{"collection":[{"urn":"soundcloud:tracks:12\n"}]}`,
		`{"collection":null}`,
		`[]`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		src := &service{api: nil, media: nil, known: newNotes(), lists: newListing(), key: "soundcloud:1"}

		var tracks page[track]

		if json.Unmarshal(data, &tracks) == nil {
			checkTracks(t, src, tracks.Collection)
		}

		var lists page[playlist]

		if json.Unmarshal(data, &lists) == nil {
			checkPlaylists(t, src, lists.Collection)
		}
	})
}

// FuzzAPIAnswer feeds arbitrary bytes to the reader of an error answer, as the API can send with
// a status gofi does not name. It checks that the failure is an [*apiError] with that status and
// a message of valid UTF-8 cut to 200 characters and an ellipsis.
//
// The seed corpus holds an answer with a message, one whose message is longer than the limit and
// ends in a character of several bytes, and answers that do not decode.
func FuzzAPIAnswer(f *testing.F) {
	long := make([]byte, 0, 3*messageLimit)
	for range messageLimit + 1 {
		long = append(long, "é"...)
	}

	for _, seed := range []string{
		`{"message":"Internal error"}`,
		`{"message":"` + string(long) + `"}`,
		`{"message":"` + "\xff\xfe" + `"}`,
		`not json`,
		``,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		apiErr, ok := errors.AsType[*apiError](apiAnswer(http.StatusInternalServerError, data))
		if !ok || apiErr.Status != http.StatusInternalServerError {
			t.Fatalf("answered %v", apiErr)
		}

		if !utf8.ValidString(apiErr.Message) || utf8.RuneCountInString(apiErr.Message) > messageLimit+1 {
			t.Fatalf("kept the message %q", apiErr.Message)
		}
	})
}

// checkTracks turns the tracks of a page into the source's tracks and fails the test for a kept
// track whose ref is not a track URN, or whose note the source does not remember.
//
// Parameters:
//   - t: the test.
//   - src: the source.
//   - items: the tracks as the API wrote them.
func checkTracks(t *testing.T, src *service, items []track) {
	t.Helper()

	converted := src.tracksOf(items)
	if len(converted) > len(items) {
		t.Fatalf("kept %d tracks of %d", len(converted), len(items))
	}

	for i := range converted {
		if checkTrack(converted[i].Ref) != nil || converted[i].AlbumRef != converted[i].Ref {
			t.Fatalf("kept the track %+v", converted[i])
		}

		checkNote(t, src, converted[i].Ref)
	}
}

// checkPlaylists turns the playlists of a page with a playlist URN into the source's playlists,
// as a search does. It fails the test for a kept playlist whose ref is another URN, or whose
// note the source does not remember.
//
// Parameters:
//   - t: the test.
//   - src: the source.
//   - items: the playlists as the API wrote them.
func checkPlaylists(t *testing.T, src *service, items []playlist) {
	t.Helper()

	for i := range items {
		if !playlistURN.MatchString(items[i].URN) {
			continue
		}

		list := src.playlistOf(&items[i])
		if list.Ref != items[i].URN {
			t.Fatalf("kept the playlist %+v", list)
		}

		checkNote(t, src, list.Ref)
	}
}

// checkNote fails the test when the source does not remember a ref's note, or when the note's
// artwork address changes when it is resized a second time.
//
// Parameters:
//   - t: the test.
//   - src: the source.
//   - ref: the ref.
func checkNote(t *testing.T, src *service, ref string) {
	t.Helper()

	found, ok := src.known.get(ref)
	if !ok {
		t.Fatalf("forgot the note of %q", ref)
	}

	if once := artURL(found.artwork); artURL(once) != once {
		t.Fatalf("resized %q to %q and then to %q", found.artwork, once, artURL(once))
	}
}
