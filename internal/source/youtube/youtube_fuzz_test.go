// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Fuzz limits.
const (
	// maxFuzzOutput is the largest yt-dlp output the fuzz targets read. Every seed fits within
	// it, and a run on output of that size is fast.
	maxFuzzOutput = 1 << 16
	// fuzzKey is the source key the fuzz targets convert entries for.
	fuzzKey = "youtube:1"
)

// FuzzDecodeListing feeds arbitrary bytes to the listing decoder as the last line of yt-dlp's
// output, as a listing or a video prints it. It turns the entries into tracks and playlists as
// the source does. It checks that:
//   - a failure wraps [ytdlp.ErrBadOutput].
//   - every track has a video ID as its ref and album ref, trimmed text and no negative length.
//   - every playlist and feed playlist has a playlist ID.
//   - a remembered thumbnail is a link.
//
// The seed corpus has the yt-dlp listings of the unit tests: a video, a search, a playlist
// search, a playlist, the feed of the user's playlists, watch later and history. It also has
// output with lines before the JSON, and entries that are hidden, upcoming or of other kinds.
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
		"[youtube] Extracting\n{\"id\":\"Xb1-3_zQ0aA\",\"title\":\"  Night  \",\"duration\":-4}\n",
		`{"entries":[{"id":"Xb1-3_zQ0aA","title":"[Private video]"},{"id":"Xb1-3_zQ0aB","live_status":"is_upcoming"},` +
			`{"id":"Xb1-3_zQ0aC","availability":"needs_auth"},{"id":"too short","ie_key":"Youtube"},` +
			`{"_type":"url","ie_key":"YoutubeTab","id":"VLPLabc","url":"https://www.youtube.com/playlist?list=x y"}]}`,
		`{"entries":[{"id":"Xb1-3_zQ0aA","duration":4.5,` +
			`"thumbnails":[{"url":" https://i.ytimg.com/a.jpg","width":-1,"height":-1}]}]}`,
		"\n\n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, out []byte) {
		if len(out) > maxFuzzOutput {
			return
		}

		listing, err := decodeEntry(ytdlp.LastLine(out))
		if err != nil {
			if !errors.Is(err, ytdlp.ErrBadOutput) {
				t.Fatalf("failed without ErrBadOutput: %v", err)
			}

			return
		}

		checkListing(t, &listing)
	})
}

// checkListing fails the test for a track, playlist, feed playlist or thumbnail of a listing
// that breaks what the converters promise.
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
