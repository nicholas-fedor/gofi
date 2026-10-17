// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec" //nolint:depguard // The harness checks for ffmpeg, which YouTube's audio needs.
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// YouTube is a fake of what gofi's YouTube source reaches: a yt-dlp on the sandbox's PATH that
// answers the runs gofi makes from fixtures, and a media server that serves a WebM file by byte
// ranges, as YouTube's media hosts do. Nothing reaches YouTube.
type YouTube struct {
	// server serves the media.
	server *httptest.Server
	// dir holds the fake yt-dlp.
	dir string
	// data is the media file.
	data []byte
	// ranges are the Range headers of the media requests, in order.
	ranges []string
	// mu guards ranges.
	mu sync.Mutex
}

// The fake YouTube's videos.
const (
	// YouTubeFirst is the ID of the first video the search finds.
	YouTubeFirst = "e2eVideoA01"
	// YouTubeFirstTitle is its title.
	YouTubeFirstTitle = "Fake Night Drive"
	// YouTubeSecond is the ID of the second video, which a link names.
	YouTubeSecond = "e2eVideoB02"
	// YouTubeSecondTitle is its title.
	YouTubeSecondTitle = "Fake Highway"
	// YouTubePlaylist is the ID of the playlist the playlist search finds, which holds both
	// videos.
	YouTubePlaylist = "PLe2eFakeRoadTrip0001"
	// YouTubePlaylistTitle is its title.
	YouTubePlaylistTitle = "Fake Road Trip"
	// YouTubeWatchLater is the ID of the signed-in user's Watch later, which the listing of their
	// playlists names, as YouTube's Playlists page does, and which holds both videos.
	YouTubeWatchLater = "WL"
	// youtubeMedia is the fixture the media server serves, from the module root.
	youtubeMedia = "internal/sources/youtube/cues/testdata/dash.webm"
	// youtubeLength is the fixture's length in seconds.
	youtubeLength = 45.0
	// youtubeURLLife is how long the fake's media URL lasts, as YouTube's signed URLs do.
	youtubeURLLife = 6 * time.Hour
	// youtubeChunk is the most bytes yt-dlp says one media request may ask for.
	youtubeChunk = 10 << 20
	// scriptMode is the mode of the fake yt-dlp, which runs.
	scriptMode = 0o700
	// ytdlpArgvFile is the file in the sandbox's home that the fake yt-dlp writes each run's
	// arguments to.
	ytdlpArgvFile = "yt-dlp-argv"
	// argSeparator ends each argument of a run in ytdlpArgvFile, which holds one run a line.
	argSeparator = "\x1f"
)

// The keys and values of yt-dlp's info dictionaries that the fake's answers repeat.
const (
	// infoType is the key of an entry's type.
	infoType = "_type"
	// infoURL is the key of an entry's page or media, and the type of a flat entry.
	infoURL = "url"
	// infoPlaylist is the type of a listing, such as a search's.
	infoPlaylist = "playlist"
	// infoTitle is the key of an entry's title.
	infoTitle = "title"
	// playlistVideos is how many videos the fake playlist holds.
	playlistVideos = 2
)

// fakeYtdlp is the fake yt-dlp, a POSIX shell script that answers by the arguments it gets. Its
// verbs are what it prints for a search, for a resolve, for the second video's metadata, for the
// playlist search, for the listing of the signed-in user's playlists, and for the listings of
// the playlist and of Watch later, and an empty listing for the lookup of a playlist's
// thumbnail. It finds a resolve by the start of gofi's media template. Each run first appends
// its arguments to ytdlpArgvFile in HOME, one line a run with each argument ended by
// argSeparator, in a single write, so runs at the same time do not mix their lines.
const fakeYtdlp = `#!/bin/sh
# A fake yt-dlp for gofi's end-to-end tests: it answers the runs gofi makes and reaches nothing.
args="$*"
if [ -n "$HOME" ]; then
	line=$(printf '%%s\037' "$@")
	printf '%%s\n' "$line" >> "$HOME/` + ytdlpArgvFile + `"
fi
case "$args" in
*--version*)
	echo 2026.08.19
	;;
*--playlist-end*)
	echo '{"_type": "playlist", "entries": []}'
	;;
*ytsearch*)
	cat <<'JSON'
%[1]s
JSON
	;;
*search_query*)
	cat <<'JSON'
%[4]s
JSON
	;;
*feed/playlists*)
	cat <<'JSON'
%[6]s
JSON
	;;
*'"video":%%(.{id'*)
	cat <<'JSON'
%[2]s
JSON
	;;
*` + YouTubeSecond + `*)
	cat <<'JSON'
%[3]s
JSON
	;;
*list=` + YouTubePlaylist + `*|*list=` + YouTubeWatchLater + `*)
	cat <<'JSON'
%[5]s
JSON
	;;
*)
	echo "ERROR: the fake yt-dlp has no answer for: $args" >&2
	exit 2
	;;
esac
`

// ErrNoFFmpeg is returned by [NewYouTube] where ffmpeg, which decodes YouTube's audio, is not
// installed.
var ErrNoFFmpeg = errors.New("ffmpeg is not installed")

// NewYouTube starts the media server and writes the fake yt-dlp. The caller closes it.
//
// Returns:
//   - *YouTube: the fake.
//   - error: [ErrNoFFmpeg], [ErrNoModule], or the fixture or file failure.
func NewYouTube() (*YouTube, error) {
	_, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, ErrNoFFmpeg
	}

	root, err := ModuleRoot()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(filepath.Join(root, youtubeMedia))
	if err != nil {
		return nil, fmt.Errorf("read the YouTube fixture: %w", err)
	}

	dir, err := os.MkdirTemp("", "gofi-e2e-yt-")
	if err != nil {
		return nil, fmt.Errorf("create the fake yt-dlp: %w", err)
	}

	yt := &YouTube{server: nil, dir: dir, data: data, ranges: nil, mu: sync.Mutex{}}

	yt.server = httptest.NewServer(http.HandlerFunc(yt.serve))

	script, err := yt.script()
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "yt-dlp"), []byte(script), scriptMode)
	}

	if err != nil {
		yt.Close()

		return nil, fmt.Errorf("write the fake yt-dlp: %w", err)
	}

	return yt, nil
}

// AddYouTube turns YouTube on in the sandbox with gofi source add youtube, which runs the fake
// yt-dlp for its version.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox, whose PATH holds the fake.
//   - flags: the command's flags, such as --cookies-from-browser firefox, or none for no account.
//
// Returns:
//   - error: the command failure.
func AddYouTube(ctx context.Context, sb *Sandbox, flags ...string) error {
	_, err := sb.Run(ctx, "", append([]string{"source", "add", "youtube"}, flags...)...)

	return err
}

// YtdlpRuns returns the arguments of every run of the fake yt-dlp in the sandbox so far, in the
// order the runs started.
//
// Parameters:
//   - sb: the sandbox, whose home holds the runs' arguments.
//
// Returns:
//   - [][]string: one argument list a run.
//   - error: the read failure, or none when no run has written yet.
func YtdlpRuns(sb *Sandbox) ([][]string, error) {
	data, err := os.ReadFile(filepath.Join(sb.Home, ytdlpArgvFile))

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the fake yt-dlp's runs: %w", err)
	default:
	}

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	runs := make([][]string, 0, len(lines))

	for _, line := range lines {
		runs = append(runs, strings.Split(strings.TrimSuffix(line, argSeparator), argSeparator))
	}

	return runs, nil
}

// Close stops the media server and removes the fake yt-dlp.
func (y *YouTube) Close() {
	y.server.Close()

	_ = os.RemoveAll(y.dir)
}

// Env returns the environment that puts the fake yt-dlp first on the PATH, for
// [Options.Env].
//
// Returns:
//   - []string: the PATH entry.
func (y *YouTube) Env() []string {
	return []string{"PATH=" + y.dir + string(os.PathListSeparator) + os.Getenv("PATH")}
}

// Ranges returns the Range headers of the media requests so far, in order.
//
// Returns:
//   - []string: the headers, such as bytes=0-65535.
func (y *YouTube) Ranges() []string {
	y.mu.Lock()
	defer y.mu.Unlock()

	return append([]string(nil), y.ranges...)
}

// record keeps the Range header of a media request.
//
// Parameters:
//   - header: the header, or "" for a request of the whole file.
func (y *YouTube) record(header string) {
	y.mu.Lock()
	defer y.mu.Unlock()

	y.ranges = append(y.ranges, header)
}

// script returns the fake yt-dlp, whose answers are what the real one prints: a flat search, a
// resolve through gofi's media template, a video's metadata, a flat playlist search, a flat
// playlist listing, and the flat listing of the signed-in user's playlists, which names the
// playlist and Watch later, as YouTube's Playlists page does.
//
// Returns:
//   - string: the script.
//   - error: the encoding failure.
func (y *YouTube) script() (string, error) {
	video := func(id, title, channel string) map[string]any {
		return map[string]any{
			infoType: infoURL, "ie_key": "Youtube", "id": id, infoURL: "https://www.youtube.com/watch?v=" + id,
			infoTitle: title, "duration": youtubeLength, "channel": channel, "uploader": channel,
		}
	}

	search := map[string]any{
		infoType: infoPlaylist, "id": "fake drive",
		"entries": []any{
			video(YouTubeFirst, YouTubeFirstTitle, "E2E Band - Topic"),
			video(YouTubeSecond, YouTubeSecondTitle, "E2E Band"),
		},
	}

	// The media URL expires as YouTube's do, hours on, so gofi keeps it for the opens after.
	expires := strconv.FormatInt(time.Now().Add(youtubeURLLife).Unix(), 10)

	resolve := map[string]any{
		"video": map[string]any{
			"id": YouTubeFirst, infoTitle: YouTubeFirstTitle, "extractor": "youtube", "extractor_key": "Youtube",
			"webpage_url": "https://www.youtube.com/watch?v=" + YouTubeFirst, "is_live": false,
		},
		"format": map[string]any{
			"format_id": "251", infoURL: y.server.URL + "/videoplayback?expire=" + expires + "&sig=fake", "ext": "webm",
			"acodec": "opus", "container": "webm_dash", "protocol": "http", "filesize": len(y.data),
			"duration": youtubeLength, "http_headers": map[string]string{"User-Agent": "gofi-e2e"},
			"downloader_options": map[string]int{"http_chunk_size": youtubeChunk},
		},
	}

	second := map[string]any{
		"id": YouTubeSecond, infoTitle: YouTubeSecondTitle, "channel": "E2E Band", "duration": youtubeLength,
	}

	playlists, feed := playlistAnswers()

	listing := map[string]any{
		infoType: infoPlaylist, "id": YouTubePlaylist, infoTitle: YouTubePlaylistTitle, "channel": "E2E Band",
		"entries": []any{
			video(YouTubeFirst, YouTubeFirstTitle, "E2E Band - Topic"),
			video(YouTubeSecond, YouTubeSecondTitle, "E2E Band"),
		},
	}

	replies := []any{search, resolve, second, playlists, listing, feed}
	answers := make([]any, 0, len(replies))

	for _, answer := range replies {
		data, err := json.Marshal(answer)
		if err != nil {
			return "", fmt.Errorf("encode the fake's answers: %w", err)
		}

		answers = append(answers, string(data))
	}

	return fmt.Sprintf(fakeYtdlp, answers...), nil
}

// serve answers a media request with the bytes it asks for.
func (y *YouTube) serve(resp http.ResponseWriter, req *http.Request) {
	if !strings.HasSuffix(req.URL.Path, "/videoplayback") {
		resp.WriteHeader(http.StatusNotFound)

		return
	}

	y.record(req.Header.Get("Range"))

	http.ServeContent(resp, req, "", time.Time{}, bytes.NewReader(y.data))
}

// playlistAnswers returns the fake's flat listings of playlists: the playlist search, which
// finds the playlist, and the signed-in user's playlists, which name the playlist and Watch
// later, as YouTube's Playlists page does.
//
// Returns:
//   - search: the playlist search.
//   - feed: the user's playlists.
//
//nolint:nonamedreturns // Same-type returns need names.
func playlistAnswers() (search, feed map[string]any) {
	roadTrip := map[string]any{
		infoType: infoURL, "ie_key": "YoutubeTab", "id": YouTubePlaylist,
		infoURL: "https://www.youtube.com/playlist?list=" + YouTubePlaylist, infoTitle: YouTubePlaylistTitle,
		"channel": "E2E Band", "playlist_count": playlistVideos,
	}

	watchLater := map[string]any{
		infoType: infoURL, "ie_key": "YoutubeTab", "id": YouTubeWatchLater,
		infoURL: "https://www.youtube.com/playlist?list=" + YouTubeWatchLater, infoTitle: "Watch later",
		"playlist_count": playlistVideos,
	}

	search = map[string]any{infoType: infoPlaylist, "id": "fake drive", "entries": []any{roadTrip}}
	feed = map[string]any{
		infoType: infoPlaylist, "id": "playlists", infoTitle: "Playlists", "entries": []any{roadTrip, watchLater},
	}

	return search, feed
}
