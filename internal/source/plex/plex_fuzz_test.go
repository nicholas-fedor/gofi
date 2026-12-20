// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// Fuzz limits.
const (
	// maxFuzzBody is the largest response body the fuzz target reads. Every seed fits in it, and
	// each run is still fast.
	maxFuzzBody = 1 << 16
	// fuzzHubLimit is the most results of each search group the fuzz target keeps.
	fuzzHubLimit = 3
)

// FuzzDecodeListing feeds arbitrary bytes, as any server can send, to the decoder of a server
// response. A server returns them both to a listing and to a search. The client decodes them as
// it decodes every response, within the same limits.
// Then it turns the items into gofi's artists, albums, playlists and tracks as the server does.
// It checks that:
//   - Every listed item has a rating key.
//   - Each search group kept is a music group of 1 to 3 results with rating keys.
//   - Every converted track has a ref, a bitrate of at least 0 and gain data a source may give.
//
// The seed corpus holds:
//   - The listings of the unit tests with fields hoisted onto the body.
//   - A track with its file and streams.
//   - Levels sent as numbers, strings, null and words.
//   - Search groups of every type.
//   - Bodies that are not responses.
func FuzzDecodeListing(f *testing.F) {
	for _, seed := range []string{
		`{"MediaContainer":{"parentTitle":"Mezzanine","grandparentTitle":"Massive Attack","parentYear":1998,
		"parentIndex":1,"parentRatingKey":"6","Metadata":[
			{"ratingKey":"7","type":"track","title":"Angel"},
			{"ratingKey":"8","type":"track","title":"Teardrop","parentTitle":"Single","parentIndex":2,
				"parentRatingKey":5},
			{"type":"track","title":"All tracks"}],
		"Directory":[{"ratingKey":9,"type":"album","title":"Protection","parentTitle":"Massive Attack"}]}}`,
		`{"MediaContainer":{"totalSize":3,"Metadata":[{"ratingKey":"1"},{"ratingKey":"2"},{"ratingKey":"3"}]}}`,
		`{"MediaContainer":{"Metadata":[{"ratingKey":7,"title":"Angel","grandparentTitle":"Massive Attack",
		 "index":1,"parentIndex":1,"year":1998,"duration":379000,"addedAt":1700000000,
		 "Genre":[{"tag":"Trip Hop"},{"tag":"Electronic"}],
		 "Media":[{"audioCodec":"flac","bitrate":2304,"Part":[{"key":"/library/parts/7/1700000000/file.flac",
		  "container":"flac","size":42,"Stream":[{"streamType":4,"codec":"lrc"},
		  {"streamType":2,"codec":"flac","bitDepth":24,"samplingRate":96000,"bitrate":2298,
		   "gain":"-7.5","peak":0.98,"albumGain":null,"albumPeak":"NaN"}]}]}]},
		 {"ratingKey":"8","Media":[{"bitrate":-1,"Part":[{"key":"","Stream":[{"streamType":2,"gain":"1e999"}]}]}]}]}}`,
		`{"MediaContainer":{"Hub":[
			{"type":"artist","Directory":[{"ratingKey":"1","title":"Massive Attack"}]},
			{"type":"album","Metadata":[{"ratingKey":"2"},{"ratingKey":"3"},{"ratingKey":"4"},{"ratingKey":"5"}]},
			{"type":"track","Metadata":[{"title":"no key"}]},
			{"type":"movie","Metadata":[{"ratingKey":"6"}]}]}}`,
		`{"MediaContainer":{"size":0,"totalSize":0}}`,
		`{"MediaContainer":{"Metadata":[{"ratingKey":true}]}}`,
		`{"MediaContainer":null}`,
		`[]`,
	} {
		f.Add([]byte(seed))
	}

	var body atomic.Pointer[[]byte]

	answer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(*body.Load())
	}))
	f.Cleanup(answer.Close)

	media, err := pms.NewMediaServer(httpx.NewClient(), answer.URL, "gofi-client-1", secrets.New("server-token-1"))
	require.NoError(f, err)

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		body.Store(&data)

		server := &server{key: "plex:1", playlistArt: map[string]string{}}

		items, err := media.Children(t.Context(), "1")
		if err == nil {
			checkItems(t, server, items)
		}

		hubs, err := media.Search(t.Context(), "1", "fuzz", fuzzHubLimit)
		if err != nil {
			return
		}

		for _, hub := range hubs {
			music := hub.Type == pms.ItemArtist || hub.Type == pms.ItemAlbum || hub.Type == pms.ItemTrack
			if !music || len(hub.Metadata) == 0 || len(hub.Metadata) > fuzzHubLimit {
				t.Fatalf("kept the search group %+v", hub)
			}

			checkItems(t, server, hub.Metadata)
		}
	})
}

// checkItems fails the test for a listed item without a rating key, or for a track converted
// from the items that gofi could not open or play. It converts the items into every kind of
// listing, so that any panic in the converters shows.
//
// Parameters:
//   - t: the test.
//   - server: the server that converts them.
//   - items: the items.
func checkItems(t *testing.T, server *server, items []pms.Metadata) {
	t.Helper()

	for i := range items {
		if items[i].RatingKey == "" {
			t.Fatalf("kept the item %+v without a rating key", items[i])
		}
	}

	catalog.Convert(items, server.album)
	catalog.Convert(items, server.artist)
	catalog.Convert(items, server.playlist)
	server.keepPlaylistArt(catalog.Page[pms.Metadata]{Items: items, Total: len(items)}, 0)

	for _, track := range catalog.Playable(items, server.track) {
		checkTrack(t, &track)
	}
}

// checkTrack fails the test for a converted track gofi could not open or play: one without a
// ref, with a negative bitrate, or with gain data past what [audio.NewGain] keeps.
//
// Parameters:
//   - t: the test.
//   - track: the track.
func checkTrack(t *testing.T, track *catalog.Track) {
	t.Helper()

	if track.Ref == "" || track.Format.Bitrate < 0 {
		t.Fatalf("kept the track %+v", track)
	}

	if !plausibleGain(&track.Gain) {
		t.Fatalf("kept the gain %+v", track.Gain)
	}
}

// plausibleGain reports whether gain data has only values [audio.NewGain] keeps: a known
// gain within 50 dB either way, a known peak above 0 and at most 10, and zero for the rest.
//
// Parameters:
//   - gain: the gain data.
//
// Returns:
//   - bool: true when every value is one a source may give.
func plausibleGain(gain *audio.Gain) bool {
	gainOK := func(value float64, known bool) bool {
		return (known && !math.IsNaN(value) && math.Abs(value) <= 50) || (!known && value == 0)
	}

	peakOK := func(value float64, known bool) bool {
		return (known && value > 0 && value <= 10) || (!known && value == 0)
	}

	return gainOK(gain.TrackGain, gain.TrackGainKnown) && gainOK(gain.AlbumGain, gain.AlbumGainKnown) &&
		peakOK(gain.TrackPeak, gain.TrackPeakKnown) && peakOK(gain.AlbumPeak, gain.AlbumPeakKnown)
}
