// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/innertube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

const (
	// askedSize is the size of the file the tests' media server has.
	askedSize = 8 << 10
	// opusSig is the sig value of the Opus file's address.
	opusSig = "opus"
	// aacSig is the sig value of the AAC file's address.
	aacSig = "aac"
)

// askedURL returns the address YouTube itself gives for a file, which expires in an hour.
//
// Parameters:
//   - sig: the file's sig value.
//
// Returns:
//   - string: the address.
func askedURL(sig string) string {
	return "https://" + assignedHost + "/videoplayback?expire=" +
		strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10) + "&sig=" + sig
}

// answerFiles answers a request for a video with one file for each of YouTube's two apps.
//
// Parameters:
//   - size: the size it gives the files.
//
// Returns:
//   - func(asked *youtubetest.Request) any: the answers.
func answerFiles(size int) func(asked *youtubetest.Request) any {
	return func(asked *youtubetest.Request) any {
		video := youtubetest.Video{ID: asked.VideoID, Title: "Night Drive", Seconds: 45}

		switch asked.Context.Client.Name {
		case youtubetest.OpusApp:
			return youtubetest.PlayerPage(&video, youtubetest.AudioFormat(251, youtubetest.OpusType, askedURL(opusSig), size))
		case youtubetest.AACApp:
			return youtubetest.PlayerPage(&video, youtubetest.AudioFormat(140, youtubetest.AACType, askedURL(aacSig), size))
		default:
			return nil
		}
	}
}

// refuseVideo answers a request for a video with a refusal in both of YouTube's apps.
//
// Parameters:
//   - reason: YouTube's reason.
//
// Returns:
//   - func(asked *youtubetest.Request) any: the answers.
func refuseVideo(reason string) func(asked *youtubetest.Request) any {
	return func(asked *youtubetest.Request) any {
		if asked.Endpoint != youtubetest.EndpointPlayer {
			return nil
		}

		return youtubetest.RefusedPage("ERROR", reason)
	}
}

// newAskResolver returns a resolver that a fake of YouTube itself answers, and that reads the files
// from a media server.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - answer: the fake's answers.
//
// Returns:
//   - *Resolver: the resolver.
//   - *youtubetest.API: the fake, which records the requests.
//   - *youtubetest.Media: the media server, whose file has 8 KiB.
func newAskResolver(
	t *testing.T, yt *ytdlptest.Fake, answer func(asked *youtubetest.Request) any,
) (*Resolver, *youtubetest.API, *youtubetest.Media) {
	t.Helper()

	api := youtubetest.NewAPI(t, answer)
	media := youtubetest.NewMedia(t, bytes.Repeat([]byte("a"), askedSize))
	cfg := offlineConfig(yt.Runner())

	cfg.Tube = innertube.NewClient(&http.Client{}, api.URL())
	cfg.Client = youtubetest.Redirect(t, media.Server())

	return New(cfg), api, media
}

// TestAsk covers a video YouTube itself serves. The resolver takes the Opus file once it has read the
// file's last KiB, and runs no yt-dlp. The cache keeps the file.
func TestAsk(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t)
	resolver, api, media := newAskResolver(t, yt, answerFiles(askedSize))

	file, again, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.True(t, again, "yt-dlp may resolve the video when YouTube refuses the URL")

	assert.Equal(t, "251", file.FormatID)
	assert.Contains(t, file.URL, "sig="+opusSig)
	assert.Equal(t, int64(askedSize), file.Size)
	assert.Equal(t, 45*time.Second, file.Duration)
	assert.NotEmpty(t, file.Header.Get("User-Agent"))
	assert.True(t, file.asked)
	assert.True(t, file.Fetchable())

	ranges, sigs := media.Requests()
	assert.Equal(t, []string{"bytes=7168-8191"}, ranges)
	assert.Equal(t, []string{opusSig}, sigs)

	_, again, err = resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.True(t, again)
	assert.Len(t, api.Requests(), 2, "one request for each app")
	assert.Empty(t, yt.Runs(t))
}

// TestLearn covers the audio that came with a video's details. The resolver keeps a file that YouTube
// serves whole, and resolving the video then sends YouTube no request.
func TestLearn(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t)
	resolver, api, _ := newAskResolver(t, yt, answerFiles(askedSize))
	offered := []innertube.Audio{{URL: askedURL(opusSig), ID: "251", Extension: "webm", Size: askedSize, Duration: time.Minute}}

	resolver.Learn(t.Context(), testVideo, offered)

	file, again, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.True(t, again)
	assert.Equal(t, "251", file.FormatID)
	assert.Empty(t, api.Requests())
}

// TestLearnNothing covers the audio the resolver does not keep. That is none at all, a file YouTube serves
// only in part, and one of a video whose address YouTube refused before.
func TestLearnNothing(t *testing.T) {
	t.Parallel()

	whole := innertube.Audio{URL: askedURL(opusSig), ID: "251", Extension: "webm", Size: askedSize, Duration: time.Minute}
	partial := whole

	partial.Size *= 2

	for name, tt := range map[string]struct {
		offered []innertube.Audio
		refused bool
	}{
		"no audio":       {offered: nil, refused: false},
		"partial file":   {offered: []innertube.Audio{partial}, refused: false},
		"refused before": {offered: []innertube.Audio{whole}, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			resolver, _, _ := newAskResolver(t, ytdlptest.New(t), answerFiles(askedSize))

			if tt.refused {
				resolver.Drop(testVideo, &Audio{URL: askedURL(opusSig), asked: true})
			}

			resolver.Learn(t.Context(), testVideo, tt.offered)

			_, kept := resolver.fresh(testVideo)
			assert.False(t, kept)
		})
	}
}

// TestAskPartial covers the files YouTube does not serve to their end. The resolver takes the AAC file
// when that is the Opus file, and turns to yt-dlp when it is both, or when the files have another size
// than YouTube says.
func TestAskPartial(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		refused []string
		size    int
		want    string
		runs    int
	}{
		"opus refused": {refused: []string{opusSig}, size: askedSize, want: "140", runs: 0},
		"both refused": {refused: []string{opusSig, aacSig}, size: askedSize, want: "251", runs: 1},
		"another size": {refused: nil, size: askedSize - 1, want: "251", runs: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", 4096)})
			resolver, _, media := newAskResolver(t, yt, answerFiles(tt.size))

			for _, sig := range tt.refused {
				media.Refuse(sig, http.StatusForbidden)
			}

			file, _, err := resolver.Format(t.Context(), testVideo)
			require.NoError(t, err)
			assert.Equal(t, tt.want, file.FormatID)
			assert.Equal(t, tt.runs == 0, file.asked)
			assert.Len(t, yt.Runs(t), tt.runs)
		})
	}
}

// TestAskOneAppHangs covers a video for which one of YouTube's apps never answers. The resolver takes the
// other app's file once the ten seconds for the answers are over.
func TestAskOneAppHangs(t *testing.T) {
	t.Parallel()

	const opusAppNumber = "101"

	served := http.NewServeMux()

	served.Handle(youtubetest.APIPath, youtubetest.NewAPI(t, answerFiles(askedSize)))
	served.HandleFunc("/videoplayback", func(resp http.ResponseWriter, req *http.Request) {
		http.ServeContent(resp, req, "", time.Time{}, bytes.NewReader(make([]byte, askedSize)))
	})

	synctest.Test(t, func(t *testing.T) {
		cfg := offlineConfig(ytdlptest.Missing())

		cfg.Client = &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("X-Youtube-Client-Name") == opusAppNumber {
				<-req.Context().Done()
			}

			time.Sleep(time.Millisecond)

			if req.Context().Err() != nil {
				return nil, req.Context().Err()
			}

			return httpxtest.Transport{Handler: served}.RoundTrip(req)
		})}
		cfg.Tube = innertube.NewClient(cfg.Client, "")

		start := time.Now()

		file, _, err := New(cfg).Format(t.Context(), testVideo)
		require.NoError(t, err)
		assert.Equal(t, "140", file.FormatID)
		assert.Less(t, time.Since(start), 11*time.Second)
	})
}

// TestAskOneAppFails covers a video that one of YouTube's apps never plays, such as one made for children,
// while the other app fails. The video is not marked unavailable, and plays once that app answers.
func TestAskOneAppFails(t *testing.T) {
	t.Parallel()

	var up atomic.Bool

	files := answerFiles(askedSize)

	resolver, _, _ := newAskResolver(t, ytdlptest.New(t), func(asked *youtubetest.Request) any {
		switch {
		case asked.Context.Client.Name == youtubetest.OpusApp:
			return youtubetest.RefusedPage("UNPLAYABLE", "This video is not available")
		case up.Load():
			return files(asked)
		default:
			return nil
		}
	})

	resolver.runner = ytdlptest.Missing()

	_, _, err := resolver.Format(t.Context(), testVideo)
	require.ErrorContains(t, err, "This video is not available")
	assert.False(t, resolver.Unavailable(testVideo))

	up.Store(true)

	file, _, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.Equal(t, "140", file.FormatID)
}

// TestAskRefused covers a URL YouTube gave gofi itself and refuses once the video plays. The renewal
// and every later resolve of that video go to yt-dlp. Another video still asks YouTube itself.
func TestAskRefused(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{
		Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", askedSize),
	})
	resolver, api, _ := newAskResolver(t, yt, answerFiles(askedSize))

	file, _, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	require.True(t, file.asked)

	fresh, err := resolver.Renew(t.Context(), testVideo, file, file.Size)
	require.NoError(t, err)
	assert.False(t, fresh.asked)
	assert.Len(t, yt.Runs(t), 1)
	assert.Len(t, api.Requests(), 2)

	other, _, err := resolver.Format(t.Context(), "fakeVideo02")
	require.NoError(t, err)
	assert.True(t, other.asked)
}

// TestAskRefusedOnce covers a URL that YouTube gave gofi itself and refused once, on a computer where yt-dlp
// cannot take over. The renewal and a later resolve ask YouTube itself again.
func TestAskRefusedOnce(t *testing.T) {
	t.Parallel()

	for name, runner := range map[string]*ytdlp.Runner{
		"no yt-dlp": ytdlptest.Missing(), "yt-dlp does not start": ytdlptest.Idle(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			resolver, _, _ := newAskResolver(t, ytdlptest.New(t), answerFiles(askedSize))

			resolver.runner = runner

			file, _, err := resolver.Format(t.Context(), testVideo)
			require.NoError(t, err)

			fresh, err := resolver.Renew(t.Context(), testVideo, file, file.Size)
			require.NoError(t, err)
			assert.True(t, fresh.asked)
			assert.Equal(t, file.FormatID, fresh.FormatID)

			resolver.Drop(testVideo, fresh)

			again, _, err := resolver.Format(t.Context(), testVideo)
			require.NoError(t, err)
			assert.True(t, again.asked)
		})
	}
}

// TestAskRenew covers a URL that expired. The renewal asks YouTube itself for the same format.
func TestAskRenew(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t)
	resolver, _, _ := newAskResolver(t, yt, answerFiles(askedSize))

	expired := &Audio{
		FormatID: "140", asked: true, URL: "https://" + assignedHost + "/videoplayback?expire=1&sig=" + aacSig,
	}

	fresh, err := resolver.Renew(t.Context(), testVideo, expired, askedSize)
	require.NoError(t, err)
	assert.Equal(t, "140", fresh.FormatID)
	assert.True(t, fresh.asked)
	assert.Empty(t, yt.Runs(t))
}

// TestAskCookies covers a source with browser cookies. A video that plays without an account comes from
// YouTube itself, and one that needs the account goes to yt-dlp with the cookies.
func TestAskCookies(t *testing.T) {
	t.Parallel()

	const restricted = "fakeVideo02"

	files := answerFiles(askedSize)

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--cookies-from-browser", Stdout: youtubetest.ResolveOutput(t, "webm", 4096)},
		ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: ageMessage},
	)
	resolver, _, _ := newAskResolver(t, yt, func(asked *youtubetest.Request) any {
		if asked.VideoID == restricted {
			return nil
		}

		return files(asked)
	})

	resolver.cookies = func() (ytdlp.Args, error) { return ytdlp.Cookies("firefox:work"), nil }

	file, _, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.True(t, file.asked)
	assert.Empty(t, yt.Runs(t))

	file, _, err = resolver.Format(t.Context(), restricted)
	require.NoError(t, err)
	assert.False(t, file.asked)

	runs := yt.Runs(t)
	require.Len(t, runs, 2)
	assert.True(t, withCookies(runs[1]))
}

// TestAskCanceled covers a caller that stops waiting while YouTube answers. yt-dlp does not run after it.
func TestAskCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	yt := ytdlptest.New(t)
	resolver, _, _ := newAskResolver(t, yt, func(*youtubetest.Request) any {
		cancel()

		return nil
	})

	_, err := resolver.resolvePlay(ctx, testVideo, "")
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, yt.Runs(t))
}
