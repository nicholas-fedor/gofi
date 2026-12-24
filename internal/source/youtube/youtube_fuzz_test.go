// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// Fuzz limits.
const (
	// maxFuzzOutput is the largest yt-dlp output the fuzz targets read. Every seed fits within
	// it, and a run on output of that size is fast.
	maxFuzzOutput = 1 << 16
	// fuzzKey is the source key the fuzz targets convert entries for.
	fuzzKey = "youtube:1"
)

// FuzzDecodeListing reads arbitrary bytes as the JSON yt-dlp prints for a listing. It turns the
// entries into tracks and playlists as the source does, and checks that:
//   - every track has a video ID as its ref and album ref, trimmed text, and no negative length.
//   - every playlist and feed playlist has a playlist ID.
//   - a remembered thumbnail is a link.
//
// The seed corpus has the yt-dlp listings of the unit tests, which are a video, a search, a
// playlist search, a playlist, the feed of the user's playlists, watch later, and history. It also
// has entries that are hidden, upcoming, or of other kinds.
func FuzzDecodeListing(f *testing.F) {
	for _, name := range []string{
		"video.json", "search.json", "playlist-search.json", "playlist.json", "feed.json", "watch-later.json",
		"history.json",
	} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			f.Fatalf("read the seed %s: %v", name, err)
		}

		f.Add(data)
	}

	for _, seed := range []string{
		`{"id":"Xb1-3_zQ0aA","title":"  Night  ","duration":-4}`,
		`{"entries":[{"id":"Xb1-3_zQ0aA","title":"[Private video]"},{"id":"Xb1-3_zQ0aB","live_status":"is_upcoming"},` +
			`{"id":"Xb1-3_zQ0aC","availability":"needs_auth"},{"id":"too short","ie_key":"Youtube"},` +
			`{"_type":"url","ie_key":"YoutubeTab","id":"VLPLabc","url":"https://www.youtube.com/playlist?list=x y"}]}`,
		`{"entries":[{"id":"Xb1-3_zQ0aA","duration":4.5,` +
			`"thumbnails":[{"url":" https://i.ytimg.com/a.jpg","width":-1,"height":-1}]}]}`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, out []byte) {
		if len(out) > maxFuzzOutput {
			return
		}

		var listing entry

		if json.Unmarshal(out, &listing) != nil {
			return
		}

		checkListing(t, &listing)
	})
}

// checkListing fails the test for a track, playlist, feed playlist, or thumbnail of a listing that
// breaks what the converters promise.
//
// Parameters:
//   - t: the test.
//   - listing: the decoded listing.
func checkListing(t *testing.T, listing *entry) {
	t.Helper()

	tracks := listing.tracks(fuzzKey, lockedAvailability)
	if listing.isVideo(lockedAvailability) {
		tracks = append(tracks, listing.track(fuzzKey))
	}

	for _, track := range tracks {
		if !links.VideoID.MatchString(track.Ref) || track.AlbumRef != track.Ref || track.Duration < 0 ||
			strings.TrimSpace(track.Title) != track.Title || strings.TrimSpace(track.Artist) != track.Artist {
			t.Fatalf("kept the track %+v", track)
		}
	}

	for _, list := range listing.playlists(fuzzKey) {
		if !links.PlaylistID.MatchString(list.Ref) {
			t.Fatalf("kept the playlist %+v", list)
		}
	}

	for i := range listing.Entries {
		if id, ok := listing.Entries[i].feedID(); ok && (!links.PlaylistID.MatchString(id) || links.VideoID.MatchString(id)) {
			t.Fatalf("read the feed playlist %q", id)
		}

		if best := pickThumb(listing.Entries[i].Thumbnails); best != "" && !links.IsLink(best) {
			t.Fatalf("picked the thumbnail %q", best)
		}
	}
}
