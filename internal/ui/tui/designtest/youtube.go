// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// YouTube is a YouTube adder whose Google sign-ins start against the fake Google and whose adds
// and edits answer from memory, with the source Source names, of the type the TUI lists sources
// as. A held wait lasts until its context ends.
type YouTube[S any] struct {
	// Source is what the adds and the edits return.
	Source S
	// Err fails every add, edit and wait, and the read of the client ID, when set.
	Err error
	// StartErr fails every start when set.
	StartErr error
	// API is the fake Google the sign-ins start against.
	API *googletest.Fake
	// Tools is what the check of yt-dlp finds.
	Tools ytdlp.Toolchain
	// calls records each call, as its name, then the browser, the client or the key.
	calls []string
	// Hold makes the waits for approval last until their context ends.
	Hold bool
	// mu guards calls.
	mu sync.Mutex
}

// The boards' Google sign-in, yt-dlp and browsers.
const (
	// BoardClientID is the OAuth client ID the Add YouTube board shows cut short.
	BoardClientID = "104372688193-k2v9q3l0hbn5r8d2vjq7m4c1s6a0e.apps.googleusercontent.com"
	// BoardClientSecret is the OAuth client secret, 20 characters, which the board masks.
	BoardClientSecret = "GOCSPX-boardSecret01"
	// BoardGoogleLeft is how long the code of the Google code board has left.
	BoardGoogleLeft = 29*time.Minute + 41*time.Second
	// BoardYtdlpVersion is the version of yt-dlp the boards name.
	BoardYtdlpVersion = "2026.08.19"
	// BoardBraveProfile is the profile the boards find in Brave.
	BoardBraveProfile = "Default"
	// BoardZenProfile is the profile the boards find in Zen.
	BoardZenProfile = "Default (release)"
	// GoogleCodeLife is how long the fake Google's codes stay valid.
	GoogleCodeLife = 30 * time.Minute
)

// NewYouTube returns an adder that finds the boards' yt-dlp with Deno, starts its sign-ins
// against a fresh fake Google, and adds and edits src.
//
// Parameters:
//   - t: the test, which ends the fake Google.
//   - src: the source the adds and the edits return.
//
// Returns:
//   - *YouTube: the adder.
func NewYouTube[S any](t *testing.T, src S) *YouTube[S] {
	t.Helper()

	return &YouTube[S]{
		Source: src, Err: nil, StartErr: nil, API: googletest.New(t, nickChannel()),
		Tools: BoardToolchain(), calls: nil, Hold: false, mu: sync.Mutex{},
	}
}

// BoardToolchain returns what the boards' check of yt-dlp finds: yt-dlp 2026.08.19 and Deno
// 2.9.7.
//
// Returns:
//   - ytdlp.Toolchain: the toolchain.
func BoardToolchain() ytdlp.Toolchain {
	deno := ytdlp.Runtime{Err: nil, Name: "deno", Path: "/usr/bin/deno", Version: "2.9.7", Min: "2.3.0", Max: ""}

	return ytdlp.Toolchain{
		Ytdlp: ytdlp.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: BoardYtdlpVersion}, EJS: "0.3.1",
		Runtimes: []ytdlp.Runtime{deno},
	}
}

// BoardBrowsers returns the browsers the boards find on the computer: Brave and Zen with a
// profile each, then every other browser gofi reads cookies from, not found, in the order
// [browsers.Find] lists them.
//
// Returns:
//   - []browsers.Found: the browsers.
func BoardBrowsers() []browsers.Found {
	found := []browsers.Found{
		{Browser: "brave", Profiles: []string{BoardBraveProfile}, Found: true},
		{Browser: "zen", Profiles: []string{BoardZenProfile}, Found: true},
	}

	for _, name := range slices.Concat(browsers.Names(), browsers.Forks()) {
		if name != "brave" && name != "zen" {
			found = append(found, browsers.Found{Browser: name, Profiles: nil, Found: false})
		}
	}

	return found
}

// AddYouTube records the call and returns Source, or Err.
//
// Returns:
//   - S: Source.
//   - error: Err.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) AddYouTube(context.Context) (S, error) {
	f.record("anonymous")

	return f.Source, f.Err
}

// AddYouTubeCookies records the call with the browser and profile, and returns Source, or Err.
//
// Parameters:
//   - cookies: the browser and profile.
//
// Returns:
//   - S: Source.
//   - error: Err.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) AddYouTubeCookies(_ context.Context, cookies browsers.Cookies) (S, error) {
	f.record("cookies " + cookies.Spec())

	return f.Source, f.Err
}

// AddYouTubeGoogle records the call with the cookies beside the Google account, and waits while
// held, then returns Source, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - cookies: the cookies beside the Google account, or nil.
//
// Returns:
//   - S: Source.
//   - error: Err, or the end of a held wait.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) AddYouTubeGoogle(
	ctx context.Context, _ *youtube.GoogleLink, cookies *browsers.Cookies,
) (S, error) {
	return f.finish(ctx, "google"+cookiesCall(cookies))
}

// Called returns the calls so far, one a line.
//
// Returns:
//   - string: the calls.
func (f *YouTube[S]) Called() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return strings.Join(f.calls, "\n")
}

// EditYouTube records the call with the key, the name and the sign-in, and returns Source, or
// Err.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//   - login: how the source reaches the account.
//
// Returns:
//   - S: Source.
//   - error: Err.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) EditYouTube(_ context.Context, key, name string, login youtube.Login) (S, error) {
	f.record("edit " + key + " " + name + " " + login.Summary())

	return f.Source, f.Err
}

// EditYouTubeGoogle records the call with the key, the name and the cookies beside the Google
// account, and waits while held, then returns Source, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the source's key.
//   - name: the new name.
//   - cookies: the cookies beside the Google account, or nil.
//
// Returns:
//   - S: Source.
//   - error: Err, or the end of a held wait.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) EditYouTubeGoogle(
	ctx context.Context, key, name string, _ *youtube.GoogleLink, cookies *browsers.Cookies,
) (S, error) {
	return f.finish(ctx, "edit google "+key+" "+name+cookiesCall(cookies))
}

// FoundBrowsers returns the boards' browsers, as BoardBrowsers lists them. It records nothing,
// since every dialog that checks yt-dlp asks for them too.
//
// Returns:
//   - []browsers.Found: the browsers.
//   - error: nil.
func (*YouTube[S]) FoundBrowsers(context.Context) ([]browsers.Found, error) {
	return BoardBrowsers(), nil
}

// ProbeYouTube records the call and returns Tools.
//
// Returns:
//   - ytdlp.Toolchain: Tools.
func (f *YouTube[S]) ProbeYouTube(context.Context) ytdlp.Toolchain {
	f.record("probe")

	return f.Tools
}

// RelinkYouTube records the call and waits while held, then returns Source, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the source's key.
//
// Returns:
//   - S: Source.
//   - error: Err, or the end of a held wait.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) RelinkYouTube(ctx context.Context, key string, _ *youtube.GoogleLink) (S, error) {
	return f.finish(ctx, "relink "+key)
}

// StartYouTube records the call with the client, and starts a sign-in against the fake Google,
// or fails with StartErr.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: StartErr, or the call failure.
func (f *YouTube[S]) StartYouTube(ctx context.Context, id, secret secrets.Secret) (*youtube.GoogleLink, error) {
	f.record("start " + id.Reveal() + " " + secret.Reveal())

	return f.start(ctx)
}

// StartYouTubeAgain records the call with the key, and starts a sign-in against the fake Google,
// or fails with StartErr.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the source's key.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: StartErr, or the call failure.
func (f *YouTube[S]) StartYouTubeAgain(ctx context.Context, key string) (*youtube.GoogleLink, error) {
	f.record("again " + key)

	return f.start(ctx)
}

// YouTubeClient records the call with the key and returns the board's client ID, or Err.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - secrets.Secret: the client ID.
//   - error: Err.
func (f *YouTube[S]) YouTubeClient(_ context.Context, key string) (secrets.Secret, error) {
	f.record("client " + key)

	if f.Err != nil {
		return secrets.Secret{}, f.Err
	}

	return secrets.New(BoardClientID), nil
}

// finish records a wait and its add, waits while held, and returns Source, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - call: the call's record.
//
// Returns:
//   - S: Source.
//   - error: Err, or the end of a held wait.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *YouTube[S]) finish(ctx context.Context, call string) (S, error) {
	f.record(call)

	if f.Hold {
		<-ctx.Done()

		var none S

		return none, context.Cause(ctx) //nolint:wrapcheck // A held wait ends as its context does.
	}

	return f.Source, f.Err
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *YouTube[S]) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// start starts a sign-in against the fake Google, or fails with StartErr.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: StartErr, or the call failure.
func (f *YouTube[S]) start(ctx context.Context) (*youtube.GoogleLink, error) {
	if f.StartErr != nil {
		return nil, f.StartErr
	}

	//nolint:wrapcheck // The fake hands back the client's failure, as the manager does.
	return youtube.StartGoogle(ctx, f.API.Client(), "", secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
}

// nickChannel returns the options of the boards' fake Google: the account's channel is nick's.
//
// Returns:
//   - *googletest.Options: the options.
func nickChannel() *googletest.Options {
	var nick googletest.Options

	nick.Channel = "nick"

	return &nick
}

// cookiesCall names the cookies a fake call records.
//
// Parameters:
//   - cookies: the cookies, or nil.
//
// Returns:
//   - string: a space and the cookies' spec, or "".
func cookiesCall(cookies *browsers.Cookies) string {
	if cookies == nil {
		return ""
	}

	return " " + cookies.Spec()
}
