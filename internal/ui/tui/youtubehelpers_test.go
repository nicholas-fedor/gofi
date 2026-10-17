// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// fakeYouTube is a YouTube adder whose Google sign-ins start against the fake Google and whose
// adds answer from memory. A held wait lasts until its context ends.
type fakeYouTube struct {
	// err fails every add and wait when set.
	err error
	// startErr fails every start when set.
	startErr error
	// api is the fake Google the sign-ins start against.
	api *googletest.Fake
	// tools is what the check of yt-dlp finds.
	tools ytdlp.Toolchain
	// src is what the adds return.
	src Source
	// calls records each call, as its name, then the browser, the client or the key.
	calls []string
	// hold makes the waits for approval last until their context ends.
	hold bool
	// mu guards calls.
	mu sync.Mutex
}

// The board's Google sign-in and yt-dlp.
const (
	// boardClientID is the OAuth client ID the Add YouTube board shows cut short.
	boardClientID = "104372688193-k2v9q3l0hbn5r8d2vjq7m4c1s6a0e.apps.googleusercontent.com"
	// boardClientSecret is the OAuth client secret, 20 characters, which the board masks.
	boardClientSecret = "GOCSPX-boardSecret01"
	// boardGoogleLeft is how long the code of the Google code board has left.
	boardGoogleLeft = 29*time.Minute + 41*time.Second
	// boardYtdlpVersion is the version of yt-dlp the boards name.
	boardYtdlpVersion = "2026.08.19"
)

// The fake stands in for the admin.
var _ youtubeAdder = (*fakeYouTube)(nil)

// AddYouTube records the call and returns src, or err.
//
// Returns:
//   - Source: src.
//   - error: err.
func (f *fakeYouTube) AddYouTube(context.Context) (Source, error) {
	f.record("anonymous")

	return f.src, f.err
}

// AddYouTubeCookies records the call with the browser and profile, and returns src, or err.
//
// Parameters:
//   - cookies: the browser and profile.
//
// Returns:
//   - Source: src.
//   - error: err.
func (f *fakeYouTube) AddYouTubeCookies(_ context.Context, cookies browsers.Cookies) (Source, error) {
	f.record("cookies " + cookies.Spec())

	return f.src, f.err
}

// AddYouTubeGoogle records the call with the cookies beside the Google account, and waits while
// held, then returns src, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - cookies: the browser and profile, or nil.
//
// Returns:
//   - Source: src.
//   - error: err, or the end of a held wait.
func (f *fakeYouTube) AddYouTubeGoogle(
	ctx context.Context, _ *youtube.GoogleLink, cookies *browsers.Cookies,
) (Source, error) {
	return f.finish(ctx, "google"+cookiesCall(cookies))
}

// ProbeYouTube records the call and returns tools.
//
// Returns:
//   - ytdlp.Toolchain: tools.
func (f *fakeYouTube) ProbeYouTube(context.Context) ytdlp.Toolchain {
	f.record("probe")

	return f.tools
}

// RelinkYouTube records the call and waits while held, then returns src, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the source's key.
//
// Returns:
//   - Source: src.
//   - error: err, or the end of a held wait.
func (f *fakeYouTube) RelinkYouTube(ctx context.Context, key string, _ *youtube.GoogleLink) (Source, error) {
	return f.finish(ctx, "relink "+key)
}

// StartYouTube records the call with the client, and starts a sign-in against the fake Google,
// or fails with startErr.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: startErr, or the fake's refusal.
func (f *fakeYouTube) StartYouTube(ctx context.Context, id, secret secrets.Secret) (*youtube.GoogleLink, error) {
	f.record("start " + id.Reveal() + " " + secret.Reveal())

	if f.startErr != nil {
		return nil, f.startErr
	}

	return youtube.StartGoogle(ctx, f.api.Client(), secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
}

// StartYouTubeAgain records the call with the key, and starts a sign-in against the fake
// Google, or fails with startErr.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the source's key.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: startErr, or the fake's refusal.
func (f *fakeYouTube) StartYouTubeAgain(ctx context.Context, key string) (*youtube.GoogleLink, error) {
	f.record("again " + key)

	if f.startErr != nil {
		return nil, f.startErr
	}

	return youtube.StartGoogle(ctx, f.api.Client(), secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
}

// called returns the calls so far, one a line.
//
// Returns:
//   - string: the calls.
func (f *fakeYouTube) called() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return strings.Join(f.calls, "\n")
}

// finish records a wait and its add, waits while held, and returns src, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - call: the call's name.
//
// Returns:
//   - Source: src.
//   - error: err, or the end of a held wait.
func (f *fakeYouTube) finish(ctx context.Context, call string) (Source, error) {
	f.record(call)

	if f.hold {
		<-ctx.Done()

		return Source{}, context.Cause(ctx)
	}

	return f.src, f.err
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *fakeYouTube) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno, starts its sign-ins
// against a fresh fake Google, and adds the boards' YouTube source.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *fakeYouTube: the adder.
func newFakeYouTube(t *testing.T) *fakeYouTube {
	t.Helper()

	return &fakeYouTube{
		err: nil, startErr: nil, api: googletest.New(t, &googletest.Options{Channel: "nick"}),
		tools: boardToolchain(), calls: nil, hold: false, mu: sync.Mutex{},
		src: Source{
			Key: boardYouTubeKey, Name: youtubeDisplay, Kind: "youtube", Host: youtubeHost, InSearch: true,
			Status: StatusUnchecked,
		},
	}
}

// boardToolchain returns what the boards' check of yt-dlp finds: yt-dlp 2026.08.19 and Deno
// 2.9.7.
//
// Returns:
//   - ytdlp.Toolchain: the toolchain.
func boardToolchain() ytdlp.Toolchain {
	return ytdlp.Toolchain{
		Ytdlp: ytdlp.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: boardYtdlpVersion}, EJS: "0.3.1",
		Runtimes: []ytdlp.Runtime{{Name: "deno", Path: "/usr/bin/deno", Version: "2.9.7", Min: "2.3.0"}},
	}
}

// youtubeFormBoard returns the Add YouTube dialog its board shows: yt-dlp checked, the Google
// account row checked with the client ID and secret typed in, the Browser cookies row unchecked,
// and the focus on the secret.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubeDialog: the dialog.
func youtubeFormBoard(t *testing.T) *youtubeDialog {
	t.Helper()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)

	landOpen(t, d)

	d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewMaskedInput()
	d.clientSecret.Insert(boardClientSecret)
	d.focus = youtubeSecretControl

	t.Cleanup(d.Release)

	return d
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows: the code waiting
// for approval with 29:41 left by designNow, and the focus on Copy link.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *youtubeDialog: the dialog.
func youtubeCodeBoard(t *testing.T) *youtubeDialog {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.hold = true

	d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeGoogle)
	d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewMaskedInput()
	d.clientSecret.Insert(boardClientSecret)

	start := d.add()
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.Equal(t, youtubeWaiting, d.phase)

	d.expires = designNow().Add(boardGoogleLeft)

	t.Cleanup(d.Release)

	return d
}

// addYouTube records a YouTube account in a fresh session, beside a Subsonic one, as gofi
// source add youtube does.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func addYouTube(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindYouTube, Name: "youtube", URL: youtube.Home, InSearch: true},
	} {
		_, err = accounts.Add(t.Context(), sess.Store, nil, &acct, nil)
		require.NoError(t, err)
	}

	return sess
}

// youtubeDB opens a fresh session's database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func youtubeDB(t *testing.T) *store.Store {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	return sess.Store
}

// checks returns the rows a YouTube dialog has checked, as the mode they make.
//
// Parameters:
//   - d: the dialog.
//
// Returns:
//   - youtube.Mode: [youtube.ModeNone] for neither row, or the mode of the rows checked.
func checks(d *youtubeDialog) youtube.Mode {
	login := youtube.Login{Cookies: nil, Channel: "", Google: d.google}
	if d.cookies {
		login.Cookies = &browsers.Cookies{Browser: fallbackBrowser, Profile: ""}
	}

	return login.Mode()
}

// cookiesCall names the cookies a fake call records.
//
// Parameters:
//   - cookies: the browser and profile, or nil.
//
// Returns:
//   - string: a space and the cookies as yt-dlp names them, or "" for none.
func cookiesCall(cookies *browsers.Cookies) string {
	if cookies == nil {
		return ""
	}

	return " " + cookies.Spec()
}

// noYtdlp finds no yt-dlp, as on a system without it.
func noYtdlp() (*ytdlp.Runner, error) {
	return nil, ytdlp.ErrNoYtdlp
}

// anyYtdlp finds a yt-dlp that the tests never run, since they ask nothing of it.
func anyYtdlp() (*ytdlp.Runner, error) {
	return nil, nil //nolint:nilnil // A source built on no runner runs nothing, which these tests need.
}
