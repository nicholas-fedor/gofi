// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/innertube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// What yt-dlp 2026.08.19 prints for the videos it cannot resolve.
const (
	// ageMessage is an age-restricted video's refusal without an account.
	ageMessage = "ERROR: [youtube] " + testVideo + ": Sign in to confirm your age. This video may be " +
		"inappropriate for some users. Use --cookies-from-browser or --cookies for the authentication. " +
		"See  https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp  for how to " +
		"manually pass cookies\n"
	// botMessage is YouTube's check that the viewer is not a bot.
	botMessage = "ERROR: [youtube] " + testVideo + ": Sign in to confirm you’re not a bot. Use " +
		"--cookies-from-browser or --cookies for the authentication.\n"
	// privateMessage is a private video's refusal.
	privateMessage = "ERROR: [youtube] " + testVideo + ": Private video. Sign in if you've been granted " +
		"access to this video. Use --cookies-from-browser or --cookies for the authentication.\n"
	// goneMessage is a removed video's refusal.
	goneMessage = "ERROR: [youtube] " + testVideo + ": Video unavailable\n"
)

// TestMain runs the test binary as the fake yt-dlp when a test's resolver starts it as one, so no
// test runs the real yt-dlp or reaches YouTube.
func TestMain(m *testing.M) {
	if code, faking := ytdlptest.AnswerRun(); faking {
		os.Exit(code)
	}

	os.Exit(m.Run())
}

// trustsMedia trusts https addresses on YouTube's media hosts.
//
// Parameters:
//   - target: the media URL.
//
// Returns:
//   - bool: whether gofi fetches from it.
func trustsMedia(target *url.URL) bool {
	return target.Scheme == "https" && httpx.InDomains(target.Hostname(), []string{"googlevideo.com", "youtube.com"})
}

// newTestResolver returns a resolver that runs the fake and trusts YouTube's media hosts. It
// has no DNS lookup, which only a URL with a backup host needs.
//
// Parameters:
//   - yt: the fake yt-dlp.
//   - cookies: whether the source reads the browser cookies of Firefox's work profile.
//
// Returns:
//   - *Resolver: the resolver.
func newTestResolver(yt *ytdlptest.Fake, cookies bool) *Resolver {
	cfg := offlineConfig(yt.Runner())
	if cookies {
		cfg.Cookies = func() (ytdlp.Args, error) { return ytdlp.Cookies("firefox:work"), nil }
	}

	return New(cfg)
}

// offlineConfig returns what a resolver without a network resolves with. YouTube itself never
// answers it, which leaves the videos to yt-dlp.
//
// Parameters:
//   - runner: runs yt-dlp.
//
// Returns:
//   - *Config: the config, which trusts YouTube's media hosts and has no cookies and no DNS lookup.
func offlineConfig(runner *ytdlp.Runner) *Config {
	client := youtubetest.Offline()

	return &Config{
		Tube: innertube.NewClient(client, ""), Runner: runner, Client: client, Cookies: nil, Trusts: trustsMedia,
		Lookup: nil,
	}
}

// withCookies reports whether a run's arguments include the cookie pair.
//
// Parameters:
//   - run: the run's arguments.
//
// Returns:
//   - bool: whether it reads the browser's cookies.
func withCookies(run []string) bool {
	return slices.Contains(run, "--cookies-from-browser")
}

// TestResolveWithoutCookiesFirst covers a source with browser cookies. A video that plays without
// them resolves in one run without the cookie pair. An age-restricted one resolves in two runs, the
// second with the pair. After that, the video resolves with the cookies alone.
func TestResolveWithoutCookiesFirst(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--cookies-from-browser", Stdout: youtubetest.ResolveOutput(t, "webm", 4096)},
		ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: ageMessage},
	)
	resolver := newTestResolver(yt, true)

	file, _, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.Equal(t, int64(4096), file.Size)

	runs := yt.Runs(t)
	require.Len(t, runs, 2)
	assert.False(t, withCookies(runs[0]), "the first resolve reads no cookies")
	assert.True(t, withCookies(runs[1]), "the second resolve reads them")

	_, _, err = resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)

	runs = yt.Runs(t)
	require.Len(t, runs, 3, "the URL is not cached, so the video resolves again")
	assert.True(t, withCookies(runs[2]), "a video that needed the cookies goes straight to them")

	plain := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", 4096)})

	_, _, err = newTestResolver(plain, true).Format(t.Context(), testVideo)
	require.NoError(t, err)

	runs = plain.Runs(t)
	require.Len(t, runs, 1)
	assert.False(t, withCookies(runs[0]))
}

// TestResolveBotCheck covers YouTube's bot check. Once a resolve without cookies meets it, every
// video resolves with them for ten minutes, and then without them again.
func TestResolveBotCheck(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--cookies-from-browser", Stdout: youtubetest.ResolveOutput(t, "webm", 100)},
		ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: botMessage},
	)
	resolver := newTestResolver(yt, true)
	clock := newTestClock()

	resolver.now = clock.now

	_, err := resolver.resolvePlay(t.Context(), testVideo, "")
	require.NoError(t, err)

	_, err = resolver.resolvePlay(t.Context(), "aaaaaaaaaaa", "")
	require.NoError(t, err)

	runs := yt.Runs(t)
	require.Len(t, runs, 3)
	assert.True(t, withCookies(runs[2]), "another video goes straight to the cookies")

	clock.advance(botPause)

	_, err = resolver.resolvePlay(t.Context(), "bbbbbbbbbbb", "")
	require.NoError(t, err)

	runs = yt.Runs(t)
	require.Len(t, runs, 5)
	assert.False(t, withCookies(runs[3]), "the pause over, a resolve tries without cookies again")
}

// TestUnavailableVideos covers the videos YouTube reports unavailable. A removed one on a source
// with cookies runs no resolve with them and is marked, and warming it again runs no yt-dlp. A
// private one the account cannot see either is marked after both resolves.
func TestUnavailableVideos(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: goneMessage})
	resolver := newTestResolver(yt, true)

	assert.False(t, resolver.Unavailable(testVideo))

	require.ErrorIs(t, resolver.Warm(t.Context(), testVideo), refusal.ErrUnavailable)
	assert.True(t, resolver.Unavailable(testVideo))
	require.ErrorIs(t, resolver.Warm(t.Context(), testVideo), refusal.ErrUnavailable)

	runs := yt.Runs(t)
	require.Len(t, runs, 1, "a marked video runs no yt-dlp")
	assert.False(t, withCookies(runs[0]), "a removed video runs no resolve with cookies")

	private := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: privateMessage})
	shared := newTestResolver(private, true)

	require.ErrorIs(t, shared.Warm(t.Context(), testVideo), refusal.ErrUnavailable)
	assert.Len(t, private.Runs(t), 2, "a private video tries the account's cookies")
	assert.True(t, shared.Unavailable(testVideo))
}

// TestSignInIsNotUnavailable covers an age-restricted video on a source without cookies, and
// YouTube's rate limit. Each fails as it is and leaves the video unmarked, so it resolves again
// next time.
func TestSignInIsNotUnavailable(t *testing.T) {
	t.Parallel()

	for name, message := range map[string]string{
		"age":        ageMessage,
		"rate limit": "ERROR: [youtube] " + testVideo + ": This content isn't available, try again later.\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: message})
			resolver := newTestResolver(yt, false)

			_, _, err := resolver.Format(t.Context(), testVideo)
			require.Error(t, err)
			require.NotErrorIs(t, err, refusal.ErrUnavailable)

			_, _, err = resolver.Format(t.Context(), testVideo)
			require.Error(t, err)
			assert.False(t, resolver.Unavailable(testVideo))
			assert.Len(t, yt.Runs(t), 2)
		})
	}
}

// TestCookieNeedKeptOnSuccess covers a video whose resolve with cookies fails too. It keeps no need
// for them, and its next resolve tries without them first again.
func TestCookieNeedKeptOnSuccess(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: ageMessage})
	resolver := newTestResolver(yt, true)

	for range 2 {
		_, err := resolver.resolvePlay(t.Context(), testVideo, "")
		require.ErrorIs(t, err, refusal.ErrSignIn)
	}

	runs := yt.Runs(t)
	require.Len(t, runs, 4)
	assert.False(t, withCookies(runs[2]), "a failed resolve with cookies leaves nothing behind")
	assert.False(t, resolver.wantsCookies(testVideo))
}

// TestFailureFixes covers which failures another way can fix. A sign-in refusal is no gone video.
// Cookies fix a private video or a sign-in refusal, but not a gone video.
func TestFailureFixes(t *testing.T) {
	t.Parallel()

	assert.False(t, gone(fmt.Errorf("resolve: %w", refusal.ErrSignIn)))
	assert.True(t, gone(fmt.Errorf("resolve: %w", refusal.ErrUnavailable)))
	assert.True(t, cookiesFix(fmt.Errorf("resolve: %w", refusal.ErrPrivate)))
	assert.True(t, cookiesFix(fmt.Errorf("resolve: %w", refusal.ErrSignIn)))
	assert.False(t, cookiesFix(fmt.Errorf("resolve: %w", refusal.ErrUnavailable)))
}

// TestResolveWithoutYtdlp covers a source on a computer without yt-dlp. A video that YouTube says is gone
// is marked, one that asks to sign in fails with that, and one that YouTube gives no file for says that
// yt-dlp is missing.
func TestResolveWithoutYtdlp(t *testing.T) {
	t.Parallel()

	// tests are YouTube's reasons with the failure and whether the video is marked.
	for name, tt := range map[string]struct {
		want   error
		reason string
		gone   bool
	}{
		"gone":    {reason: "This video is unavailable", want: refusal.ErrUnavailable, gone: true},
		"sign in": {reason: "Sign in to confirm your age", want: refusal.ErrSignIn, gone: false},
		"other":   {reason: "Not here", want: toolchain.ErrNoYtdlp, gone: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			api := youtubetest.NewAPI(t, refuseVideo(tt.reason))
			cfg := offlineConfig(ytdlptest.Missing())
			cfg.Tube = innertube.NewClient(&http.Client{}, api.URL())

			resolver := New(cfg)

			_, _, err := resolver.Format(t.Context(), testVideo)
			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.gone, resolver.Unavailable(testVideo))
		})
	}
}
