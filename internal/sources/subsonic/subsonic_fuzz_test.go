// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"bytes"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// maxFuzzBody is the largest response body the fuzz target reads, which holds every seed and
// keeps each run fast.
const maxFuzzBody = 1 << 16

// FuzzDecode feeds arbitrary bytes to the response decoder, as any server can send, and turns
// what it decodes into gofi's artists, albums, playlists and tracks as the server does. It
// checks that a failure is an [*APIError] or wraps [ErrBadResponse], that a decoded response
// has the ok status, and that every converted track has a ref, a bitrate of at least 0 and gain
// data a source may give.
//
// The seed corpus holds the search3, getAlbumList2, getArtists, getAlbum and getPlaylist
// answers of the unit tests, a failed answer, replay gain values past their limits, and
// answers whose album or playlist is missing.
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

		resp, err := decode(bytes.NewReader(data), "fuzz")
		if err != nil {
			if _, sent := errors.AsType[*APIError](err); !sent && !errors.Is(err, ErrBadResponse) {
				t.Fatalf("failed without an API error or ErrBadResponse: %v", err)
			}

			return
		}

		if resp.Status != statusOK {
			t.Fatalf("decoded a response whose status is %q", resp.Status)
		}

		server := &server{
			client: nil, openSubsonic: atomic.Pointer[bool]{}, covers: map[string]string{}, key: "navidrome:1",
			mu: sync.Mutex{},
		}

		for _, track := range responseTracks(server, resp) {
			checkTrack(t, &track)
		}

		convertListings(server, resp)
	})
}

// responseTracks turns the songs of every result a response holds into tracks, as the server's
// search, album and playlist listings do.
//
// Parameters:
//   - server: the server that converts them.
//   - resp: the decoded response.
//
// Returns:
//   - []sources.Track: the playable tracks.
func responseTracks(server *server, resp *response) []sources.Track {
	var songs []Song

	if resp.SearchResult3 != nil {
		songs = append(songs, resp.SearchResult3.Song...)
	}

	if resp.Album != nil {
		songs = append(songs, resp.Album.Song...)
	}

	if resp.Playlist != nil {
		songs = append(songs, resp.Playlist.Entry...)
	}

	return listing.Playable(songs, server.track)
}

// convertListings turns the artists, albums and playlists of every result a response holds
// into gofi's listings, as the server does, so that any panic in the converters shows.
//
// Parameters:
//   - server: the server that converts them.
//   - resp: the decoded response.
func convertListings(server *server, resp *response) {
	if resp.SearchResult3 != nil {
		listing.Convert(resp.SearchResult3.Artist, server.artist)
		listing.Convert(resp.SearchResult3.Album, server.album)
	}

	if resp.AlbumList2 != nil {
		listing.Convert(resp.AlbumList2.Album, server.album)
	}

	if resp.Artist != nil {
		listing.Convert(resp.Artist.Album, server.album)
	}

	if resp.Album != nil && resp.Album.Album != nil {
		server.album(resp.Album.Album)
	}

	if resp.Artists != nil {
		listing.Convert(flatten(resp.Artists.Index), server.artist)
	}

	if resp.Playlists != nil {
		server.keepCovers(resp.Playlists.Playlist)
		listing.Convert(resp.Playlists.Playlist, server.playlist)
	}

	if resp.Playlist != nil && resp.Playlist.Playlist != nil {
		server.playlist(resp.Playlist.Playlist)
	}
}

// checkTrack fails the test for a converted track gofi could not open or play: one without a
// ref, with a negative bitrate, or with gain data past what [playback.NewGain] keeps.
//
// Parameters:
//   - t: the test.
//   - track: the track.
func checkTrack(t *testing.T, track *sources.Track) {
	t.Helper()

	if track.Ref == "" || track.Format.Bitrate < 0 {
		t.Fatalf("kept the track %+v", track)
	}

	if !plausibleGain(&track.Gain) {
		t.Fatalf("kept the gain %+v", track.Gain)
	}
}

// plausibleGain reports whether gain data holds only values [playback.NewGain] keeps: a known
// gain within 50 dB either way, a known peak above 0 and at most 10, and zero for the rest.
//
// Parameters:
//   - gain: the gain data.
//
// Returns:
//   - bool: true when every value is one a source may give.
func plausibleGain(gain *playback.Gain) bool {
	gainOK := func(value float64, known bool) bool {
		return (known && !math.IsNaN(value) && math.Abs(value) <= 50) || (!known && value == 0)
	}

	peakOK := func(value float64, known bool) bool {
		return (known && value > 0 && value <= 10) || (!known && value == 0)
	}

	return gainOK(gain.TrackGain, gain.TrackGainKnown) && gainOK(gain.AlbumGain, gain.AlbumGainKnown) &&
		peakOK(gain.TrackPeak, gain.TrackPeakKnown) && peakOK(gain.AlbumPeak, gain.AlbumPeakKnown)
}
