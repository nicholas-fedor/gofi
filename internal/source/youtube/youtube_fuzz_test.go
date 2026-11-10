// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Fuzz limits.
const (
	// maxFuzzOutput is the largest yt-dlp output the fuzz targets read, which holds every seed
	// and keeps each run fast.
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
// The seed corpus holds the yt-dlp listings of the unit tests: a video, a search, a playlist
// search, a playlist, the feed of the user's playlists, watch later and history. It also holds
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

// FuzzResolveOutput feeds arbitrary bytes to the reading of a resolve's output, as the media
// template prints it. It builds the info a download loads from it, as a resolve does. It
// checks that the info is nil or one JSON object that holds the format as its only one, with no
// cookies in the video, in the format or in its headers.
//
// The seed corpus holds resolves of the test video with a plain format and with one whose
// headers and fields carry cookies, a resolve with no video ID, and output with lines before
// the JSON.
func FuzzResolveOutput(f *testing.F) {
	video := `{"id":"dQw4w9WgXcQ","title":"Never Gonna","extractor":"youtube","live_status":"not_live",` +
		`"cookies":"SID=1"}`

	for _, seed := range []string{
		`{"video":` + video + `,"format":{"format_id":"251","url":"https://rr1---sn-abc.googlevideo.com/videoplayback",` +
			`"ext":"webm","protocol":"https","filesize":3500000,"duration":212.1,` +
			`"downloader_options":{"http_chunk_size":10485760},"http_headers":{"User-Agent":"Mozilla/5.0"}}}`,
		"[info] 251\n" + `{"video":` + video + `,"format":{"format_id":"140","cookies":"SID=1",` +
			`"http_headers":{"cookie":"SID=1","COOKIE":"SID=2","Accept":"*/*"}}}`,
		`{"video":{"title":"no id"},"format":{"format_id":"251"}}`,
		`{"video":{"id":"x"},"format":{}}`,
		`{"video":null,"format":null}`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, out []byte) {
		if len(out) > maxFuzzOutput {
			return
		}

		var (
			found  resolved
			chosen format
		)

		if json.Unmarshal(ytdlp.LastLine(out), &found) != nil || json.Unmarshal(found.Format, &chosen) != nil {
			return
		}

		header := make(http.Header, len(chosen.Headers))
		for name, value := range chosen.Headers {
			header.Set(name, value)
		}

		header.Del("Cookie")

		checkInfo(t, downloadInfo(&found, header))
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

// checkInfo fails the test for download info that is not one JSON object holding a video ID and
// the format as its only one, or that carries cookies in the video, the format or its headers.
//
// Parameters:
//   - t: the test.
//   - info: the info, or nil.
func checkInfo(t *testing.T, info []byte) {
	t.Helper()

	if info == nil {
		return
	}

	var video map[string]json.RawMessage

	if json.Unmarshal(info, &video) != nil || len(video[infoID]) == 0 {
		t.Fatalf("built the info %s", info)
	}

	var formats []map[string]json.RawMessage

	if json.Unmarshal(video[infoFormats], &formats) != nil || len(formats) != 1 {
		t.Fatalf("built the formats %s", video[infoFormats])
	}

	var headers map[string]string

	if json.Unmarshal(formats[0][infoHeaders], &headers) != nil {
		t.Fatalf("built the headers %s", formats[0][infoHeaders])
	}

	_, videoCookies := video[infoCookies]
	_, formatCookies := formats[0][infoCookies]

	if videoCookies || formatCookies {
		t.Fatalf("passed cookies on in %s", info)
	}

	for name := range headers {
		if http.CanonicalHeaderKey(name) == "Cookie" {
			t.Fatalf("passed the header %q on", name)
		}
	}
}
