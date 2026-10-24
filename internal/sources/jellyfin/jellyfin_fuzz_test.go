// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
)

// maxFuzzBody is the largest response body the fuzz target reads, which holds every seed and
// keeps each run fast.
const maxFuzzBody = 1 << 16

// FuzzDecode feeds arbitrary bytes to the response decoder as a listing, as any server can
// send, and turns its items into gofi's artists, albums, playlists and tracks as the server
// does. It checks that a failure wraps [ErrBadResponse], and that every converted track has a
// ref, a bitrate of at least 0 and gain data a source may give.
//
// The seed corpus holds the album, track and search listings of the unit tests, tracks whose
// streams hold no audio or a bitrate at the edge of an int, gains past their limits, and
// bodies that are not listings.
func FuzzDecode(f *testing.F) {
	for _, seed := range []string{
		`{"Items":[{"Name":"Mezzanine","ServerId":"srv1","Id":"al3",
			"DateCreated":"2024-05-01T10:00:00.0000000Z","RunTimeTicks":38510000000,"ProductionYear":1998,
			"IsFolder":true,"Type":"MusicAlbum","Artists":["Massive Attack"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"}],"AlbumArtist":"Massive Attack",
			"AlbumArtists":[{"Name":"Massive Attack","Id":"ar1"}],"LocationType":"FileSystem"}],
			"TotalRecordCount":1,"StartIndex":0}`,
		`{"Items":[
			{"Name":"Angel","Id":"s1","RunTimeTicks":3790000000,"ProductionYear":1998,"IndexNumber":1,
			"ParentIndexNumber":1,"Type":"Audio","Artists":["Massive Attack"],"Album":"Mezzanine",
			"AlbumId":"al3","Container":"flac","Genres":["Trip Hop","Electronic"],"MediaStreams":[
				{"Type":"Lyric","Codec":"lrc"},
				{"Type":"Audio","Codec":"flac","BitDepth":16,"SampleRate":44100,"BitRate":1010626,"Channels":2}]},
			{"Name":"Teardrop","Id":"s3","Type":"Audio","Container":"mov,mp4,m4a","NormalizationGain":-99,
			"AlbumNormalizationGain":-6.5}],"TotalRecordCount":2}`,
		`{"Items":[{"Name":"Angel Olsen","Id":"ar5","Type":"MusicArtist","AlbumCount":3}]}`,
		`{"Items":[{"Name":"Night","Id":"pl1","Type":"Playlist","ChildCount":5,` +
			`"CumulativeRunTimeTicks":2400000000}]}`,
		`{"Items":[{"Id":"s1","MediaStreams":[{"Type":"Audio","BitRate":2000000000}]}]}`,
		`{"Items":[{"Name":"no id","Type":"Audio"}],"TotalRecordCount":-1}`,
		`{"Items":[],"TotalRecordCount":0}`,
		`{"Items":null}`,
		`[]`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		var result itemsResult

		err := decode(bytes.NewReader(data), "/Items", &result)
		if err != nil {
			if !errors.Is(err, ErrBadResponse) {
				t.Fatalf("failed without ErrBadResponse: %v", err)
			}

			return
		}

		server := &server{client: nil, userID: "u1", key: "jellyfin:1"}

		listing.Convert(result.Items, server.album)
		listing.Convert(result.Items, server.artist)
		listing.Convert(result.Items, server.playlist)

		for _, track := range listing.Playable(result.Items, server.track) {
			checkTrack(t, &track)
		}
	})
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
