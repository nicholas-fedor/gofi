// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtubetest

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// Fake is a fake of what gofi's YouTube source connects to, so that gofi sends no request to
// YouTube. It puts a yt-dlp on the sandbox's PATH that answers gofi's runs from fixtures. A server
// answers YouTube's internal API and serves a WebM file by byte ranges.
type Fake struct {
	// server answers the API and serves the media.
	server *httptest.Server
	// api answers the API and records its requests.
	api *API
	// media holds the media file and records its requests.
	media *Media
	// dir holds the fake yt-dlp and Deno, and the folder with ffmpeg alone.
	dir string
	// version is the version of the fake yt-dlp, which is a day old.
	version string
	// refuses reports whether the API refuses every request.
	refuses atomic.Bool
}

// The fake YouTube's videos.
const (
	// YouTubeFirst is the ID of the first video the search finds.
	YouTubeFirst = "e2eVideoA01"
	// YouTubeFirstTitle is the first video's title.
	YouTubeFirstTitle = "Fake Night Drive"
	// YouTubeSecond is the ID of the second video, which a link names.
	YouTubeSecond = "e2eVideoB02"
	// YouTubeSecondTitle is the second video's title.
	YouTubeSecondTitle = "Fake Highway"
	// youtubePlaylist is the ID of the playlist that a search for playlists finds, which has both
	// videos.
	youtubePlaylist = "PLe2eFakeRoadTrip0001"
	// YouTubePlaylistTitle is the playlist's title.
	YouTubePlaylistTitle = "Fake Road Trip"
	// YouTubeWatchLater is the ID of the signed-in user's Watch later, which has both videos and is
	// in the listing of their playlists.
	YouTubeWatchLater = "WL"
	// youtubeMedia is the fixture the media server serves, from the module root.
	youtubeMedia = "internal/stream/seek/testdata/dash.webm"
	// mediaPath is the path the server serves the media at.
	mediaPath = "/videoplayback"
	// youtubeLength is the fixture's length in seconds.
	youtubeLength = 45
	// youtubeURLLife is how long the fake's media URL lasts.
	youtubeURLLife = 6 * time.Hour
	// youtubeChunk is the most bytes yt-dlp says one media request may ask for.
	youtubeChunk = 10 << 20
	// opusFormat is the ID of the fixture's format, which YouTube gives its best Opus files.
	opusFormat = 251
	// scriptMode is the mode of the fake yt-dlp, which runs.
	scriptMode = 0o700
	// ytdlpArgvFile is the file in the sandbox's home that the fake yt-dlp writes each run's
	// arguments to.
	ytdlpArgvFile = "yt-dlp-argv"
	// argSeparator ends each argument of a run in the file of runs' arguments, which has one line
	// per run.
	argSeparator = "\x1f"
)

// New starts the server and writes the fake yt-dlp.
//
// The caller closes it.
//
// Returns:
//   - *Fake: the fake.
//   - error: [fixture.ErrNoFFmpeg], the failure to find the module root, or the fixture or file failure.
func New() (*Fake, error) {
	err := fixture.NeedFFmpeg()
	if err != nil {
		return nil, fmt.Errorf("start the fake YouTube: %w", err)
	}

	root, err := fixture.ModuleRoot()
	if err != nil {
		return nil, fmt.Errorf("start the fake YouTube: %w", err)
	}

	data, err := os.ReadFile(filepath.Join(root, youtubeMedia))
	if err != nil {
		return nil, fmt.Errorf("read the YouTube fixture: %w", err)
	}

	dir, err := os.MkdirTemp("", "gofi-e2e-yt-")
	if err != nil {
		return nil, fmt.Errorf("create the fake yt-dlp: %w", err)
	}

	yt := &Fake{server: nil, api: nil, media: mediaFile(data), dir: dir, version: "", refuses: atomic.Bool{}}

	yt.version = time.Now().AddDate(0, 0, -1).Format("2006.01.02")
	yt.api = &API{server: nil, answer: yt.answer, asked: nil, mu: sync.Mutex{}}
	yt.server = httptest.NewServer(http.HandlerFunc(yt.serve))

	err = yt.install()
	if err != nil {
		yt.Close()

		return nil, err
	}

	return yt, nil
}

// Runs returns the arguments of every run of the fake yt-dlp in the sandbox so far, in the order
// the runs started.
//
// Parameters:
//   - home: the sandbox's home, which holds the runs' arguments.
//
// Returns:
//   - [][]string: one argument list a run.
//   - error: the read failure, or none when no run has written yet.
func Runs(home string) ([][]string, error) {
	data, err := os.ReadFile(filepath.Join(home, ytdlpArgvFile))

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

// Asked returns the requests gofi sent YouTube's internal API so far, in order.
//
// Returns:
//   - []Request: the requests, without those for a visitor ID.
func (y *Fake) Asked() []Request {
	return y.api.Requests()
}

// Close stops the server and removes the fake yt-dlp.
func (y *Fake) Close() {
	y.server.Close()

	_ = os.RemoveAll(y.dir)
}

// Env returns the environment that puts the fake yt-dlp and Deno first on the PATH and the server in the
// place of YouTube.
//
// Returns:
//   - []string: the entries.
func (y *Fake) Env() []string {
	return []string{
		"PATH=" + y.dir + string(os.PathListSeparator) + os.Getenv("PATH"), e2eenv.YouTubeEnv + "=" + y.server.URL,
	}
}

// EnvWithoutYtdlp returns the environment that puts the server in the place of YouTube on a computer
// without yt-dlp. Its PATH finds ffmpeg alone.
//
// Returns:
//   - []string: the entries.
//   - error: the failure to set up the folder of the PATH.
func (y *Fake) EnvWithoutYtdlp() ([]string, error) {
	bin := filepath.Join(y.dir, "bin")

	err := os.Mkdir(bin, scriptMode)
	if err != nil {
		return nil, fmt.Errorf("create the PATH: %w", err)
	}

	err = fixture.LinkFFmpeg(bin)
	if err != nil {
		return nil, fmt.Errorf("fill the PATH: %w", err)
	}

	return []string{"PATH=" + bin, e2eenv.YouTubeEnv + "=" + y.server.URL}, nil
}

// Ranges returns the Range headers of the media requests so far, in order.
//
// Returns:
//   - []string: the headers, such as bytes=0-65535.
func (y *Fake) Ranges() []string {
	ranges, _ := y.media.Requests()

	return ranges
}

// Refuse makes YouTube's internal API refuse every request from now on, so that gofi turns to yt-dlp.
func (y *Fake) Refuse() {
	y.refuses.Store(true)
}

// YtdlpVersion returns the version of the fake yt-dlp, which is new enough for gofi not to call it out of
// date.
//
// Returns:
//   - string: the version, such as 2026.08.19.
func (y *Fake) YtdlpVersion() string {
	return y.version
}

// answer answers a request to YouTube's internal API with the videos and the playlist the fake yt-dlp
// has.
//
// Parameters:
//   - asked: the request.
//
// Returns:
//   - any: the answer, or nil to refuse the request.
func (y *Fake) answer(asked *Request) any {
	if y.refuses.Load() {
		return nil
	}

	videos := []Video{
		{
			ID: YouTubeFirst, Title: YouTubeFirstTitle, Channel: "E2E Band - Topic", Description: "",
			Clock: "0:45", Seconds: youtubeLength,
		},
		{
			ID: YouTubeSecond, Title: YouTubeSecondTitle, Channel: "E2E Band", Description: "", Clock: "0:45",
			Seconds: youtubeLength,
		},
	}

	switch asked.Endpoint {
	case EndpointSearch:
		if asked.Params == VideoSearch {
			return SearchPage(SearchedVideo(&videos[0]), SearchedVideo(&videos[1]))
		}

		return SearchPage(ListedPlaylist(youtubePlaylist, YouTubePlaylistTitle, "E2E Band", playlistVideos))
	case EndpointBrowse:
		return PlaylistPage(videos...)
	case EndpointPlayer:
		if asked.Context.Client.Name != OpusApp {
			return nil
		}

		// gofi checks and tests a source with a video of its own choice, which plays as the first one.
		at := slices.IndexFunc(videos, func(one Video) bool { return one.ID == asked.VideoID })
		played := videos[max(at, 0)]

		played.ID = asked.VideoID

		return PlayerPage(&played, AudioFormat(opusFormat, OpusType, y.mediaURL(), len(y.media.data)))
	default:
		return nil
	}
}

// install writes the fake yt-dlp and Deno into the fake's folder.
//
// Returns:
//   - error: the failure to build or to write one.
func (y *Fake) install() error {
	ytdlp, err := y.script()
	if err != nil {
		return err
	}

	for name, script := range map[string]string{"yt-dlp": ytdlp, "deno": fakeDeno} {
		//nolint:gosec // The fakes run, so their owner needs the execute bit.
		err = os.WriteFile(filepath.Join(y.dir, name), []byte(script), scriptMode)
		if err != nil {
			return fmt.Errorf("write the fake %s: %w", name, err)
		}
	}

	return nil
}

// mediaURL returns the address of the media, which expires hours from now. gofi keeps an address that
// has not expired for the opens that follow.
//
// Returns:
//   - string: the address.
func (y *Fake) mediaURL() string {
	return y.server.URL + mediaPath + "?expire=" + strconv.FormatInt(time.Now().Add(youtubeURLLife).Unix(), 10) +
		"&sig=fake"
}

// serve answers a request to the API, or a media request with the bytes in its range.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request. Any other path gets a 404.
func (y *Fake) serve(resp http.ResponseWriter, req *http.Request) {
	switch {
	case strings.HasPrefix(req.URL.Path, APIPath):
		y.api.ServeHTTP(resp, req)
	case req.URL.Path == mediaPath:
		y.media.serve(resp, req)
	default:
		resp.WriteHeader(http.StatusNotFound)
	}
}
