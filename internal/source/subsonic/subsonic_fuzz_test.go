// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"bytes"
	"context"
	"io"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// answer is an HTTP transport that answers every request with its bytes as a JSON body.
type answer []byte

// The fuzz target's limits.
const (
	// maxFuzzBody is the largest response body the fuzz target reads. Every seed fits within it,
	// and a run on a body of that size is fast.
	maxFuzzBody = 1 << 16
	// fuzzPage is how many of each kind the fuzz target's listings request, the most a page has.
	fuzzPage = 500
)

// The API client's unit-test answers. The fuzz target seeds with them so that the server
// converts every field in them.
const (
	// everyKind is a search3 answer with two artists, two albums and two songs. It holds fields
	// gofi does not read, and one artist without an album count.
	everyKind = `{"subsonic-response":{"status":"ok","searchResult3":{
		"artist":[
			{"id":"ar1","name":"Massive Attack","albumCount":6,"coverArt":"ar-ar1"},
			{"id":"ar2","name":"Massive Attack vs Mad Professor"}
		],
		"album":[
			{"id":"al1","name":"Mezzanine","artist":"Massive Attack","artistId":"ar1","year":1998,
			 "songCount":11,"duration":3800},
			{"id":"al4","name":"No Protection","artist":"Massive Attack vs Mad Professor","artistId":"ar2",
			 "year":1995,"songCount":8,"duration":2950}
		],
		"song":[
			{"id":"s9","title":"Angel","album":"Mezzanine","artist":"Massive Attack","duration":379,
			 "track":1,"discNumber":1,"year":1998,"suffix":"flac","contentType":"audio/flac","bitRate":1011},
			{"id":"s2","title":"Risingson","album":"Mezzanine","artist":"Massive Attack","duration":298,
			 "track":2,"discNumber":1,"year":1998,"suffix":"mp3","contentType":"audio/mpeg","bitRate":320}
		]
	}}}`
	// pageOfTwo is a getAlbumList2 page of two albums, with fields gofi does not read.
	pageOfTwo = `{"subsonic-response":{"status":"ok","albumList2":{"album":[
		{"id":"al1","name":"Mezzanine","title":"Mezzanine","artist":"Massive Attack","artistId":"ar1",
		 "year":1998,"songCount":11,"duration":3800,"coverArt":"al-al1","created":"2024-05-01T10:00:00Z",
		 "genre":"Trip Hop"},
		{"id":"al2","name":"Dummy","artist":"Portishead","artistId":"ar2","year":1994,"songCount":11,
		 "duration":2940}
	]}}}`
	// pageOfOne is a getAlbumList2 page of one album.
	pageOfOne = `{"subsonic-response":{"status":"ok","albumList2":{"album":[
		{"id":"al1","name":"Mezzanine","artist":"Massive Attack","artistId":"ar1","year":1998,
		 "songCount":11,"duration":3800,"created":"2024-05-01T10:00:00Z","genre":"Trip Hop"}
	]}}}`
	// threeGroups is a getArtists answer with three index groups in the server's order. It holds
	// fields gofi does not read, and one artist without an album count.
	threeGroups = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
		"openSubsonic":true,"artists":{"ignoredArticles":"The El La Los Las Le Les","index":[
			{"name":"A","artist":[
				{"id":"ar3","name":"Air","coverArt":"ar-ar3","albumCount":4,"artistImageUrl":"https://x/a.jpg"}
			]},
			{"name":"B","artist":[
				{"id":"ar1","name":"The Beatles","albumCount":13,"starred":"2024-01-01T00:00:00Z"},
				{"id":"ar2","name":"Björk","albumCount":10}
			]},
			{"name":"#","artist":[
				{"id":"ar9","name":"+44"}
			]}
		]}}}`
)

// FuzzDecode feeds arbitrary bytes to the server as the answer to every call, as any server can
// send. The client decodes each answer, and the server turns what it decodes into gofi's
// artists, albums, playlists and tracks. It checks that every converted track has a ref, a
// bitrate of at least 0 and gain data a source may give.
//
// The seed corpus holds the search3, getAlbumList2 and getArtists answers of the API client's
// unit tests, and getAlbum and getPlaylist answers. It also holds a failed answer and replay
// gain values past their limits. Last, it holds answers whose album or playlist is missing.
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
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		client, err := api.New("http://subsonic.test", api.APIKeyAuth(secrets.New("key")), &http.Client{
			Transport: answer(data), CheckRedirect: nil, Jar: nil, Timeout: 0,
		})
		if err != nil {
			t.Fatal(err)
		}

		server := &server{
			client: client, openSubsonic: atomic.Pointer[bool]{}, covers: map[string]string{}, key: "subsonic:1",
			mu: sync.Mutex{},
		}

		for _, track := range responseTracks(t.Context(), server) {
			checkTrack(t, &track)
		}

		convertListings(t.Context(), server)
	})
}

// responseTracks turns the songs of each call that returns songs into tracks, as the
// server's search, album and playlist listings do. A call whose answer does not decode adds
// none.
//
// Parameters:
//   - ctx: bounds the calls.
//   - server: the server that calls and converts.
//
// Returns:
//   - []catalog.Track: the playable tracks.
func responseTracks(ctx context.Context, server *server) []catalog.Track {
	var songs []api.Song

	found, err := server.client.Search(ctx, "fuzz", fuzzPage, fuzzPage, fuzzPage)
	if err == nil {
		songs = append(songs, found.Songs...)
	}

	_, album, err := server.client.Album(ctx, "al1")
	if err == nil {
		songs = append(songs, album...)
	}

	_, entries, err := server.client.Playlist(ctx, "pl1")
	if err == nil {
		songs = append(songs, entries...)
	}

	return catalog.Playable(songs, server.track)
}

// convertListings turns the artists, albums and playlists of the calls that return them
// into gofi's listings, as the server does. Any panic in the converters then shows. A call whose
// answer does not decode converts nothing.
//
// Parameters:
//   - ctx: bounds the calls.
//   - server: the server that calls and converts.
func convertListings(ctx context.Context, server *server) {
	found, err := server.client.Search(ctx, "fuzz", fuzzPage, fuzzPage, fuzzPage)
	if err == nil {
		catalog.Convert(found.Artists, server.artist)
		catalog.Convert(found.Albums, server.album)
	}

	albums, _, err := server.client.AlbumList(ctx, &catalog.AlbumQuery{Sort: catalog.SortAdded}, 0, fuzzPage)
	if err == nil {
		catalog.Convert(albums, server.album)
	}

	albums, err = server.client.Artist(ctx, "ar1")
	if err == nil {
		catalog.Convert(albums, server.album)
	}

	album, _, err := server.client.Album(ctx, "al1")
	if err == nil {
		server.album(&album)
	}

	artists, err := server.client.Artists(ctx)
	if err == nil {
		catalog.Convert(artists, server.artist)
	}

	lists, err := server.client.Playlists(ctx)
	if err == nil {
		server.keepCovers(lists)
		catalog.Convert(lists, server.playlist)
	}

	list, _, err := server.client.Playlist(ctx, "pl1")
	if err == nil {
		server.playlist(&list)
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

// RoundTrip answers a request with the answer.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response, with status 200.
//   - error: nil.
func (a answer) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		Status: "200 OK", StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(bytes.NewReader(a)), Request: req,
	}, nil
}
