// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// YouTube is a manager of YouTube sources whose adds and edits answer from memory with the source
// in its Source field.
//
// Its Google sign-ins run against the fake Google with the fake's own client, whatever client the
// dialog gives, and it records each call. A held wait for approval lasts until its context ends.
type YouTube struct {
	// Err fails every add, edit, and wait when set, and the read of the client ID too.
	Err error
	// StartErr fails every start of a Google sign-in when set.
	StartErr error
	// API is the fake Google the sign-ins start against.
	API *googletest.Fake
	// calls records each call as its name followed by the browser, the client, or the key.
	calls []string
	// Tools is what the check of yt-dlp finds.
	Tools toolchain.Toolchain
	// Source is what the adds and the edits return.
	Source source.Connection
	// Hold makes the waits for approval last until their context ends.
	Hold bool
	// mu guards calls.
	mu sync.Mutex
}

// Ways are the ways a YouTube sign-in reaches the account.
//
// Its zero value turns both ways off.
type Ways struct {
	// Cookies is whether yt-dlp reads the user's YouTube session from a browser.
	Cookies bool
	// Google is whether the source reads the library through the user's Google account.
	Google bool
}

// youtubeFlow is a sign-in the fake started, with what its finish records.
type youtubeFlow struct {
	signin.Flow

	// add is what an add of the sign-in records, such as cookies brave.
	add string
	// cookies are a space and the browser the sign-in names, or "".
	cookies string
}

// WaysOf returns the ways a YouTube sign-in reaches the account.
//
// Parameters:
//   - login: the sign-in.
//
// Returns:
//   - Ways: whether it reads a browser's cookies and whether it reads a Google account.
func WaysOf(login youtubelogin.Login) Ways {
	return Ways{Cookies: login.Cookies != nil, Google: login.Google}
}

// NewYouTube returns a manager that finds the boards' yt-dlp with Deno, starts its sign-ins against
// a fresh fake Google, and returns the source passed in from its adds and edits.
//
// Parameters:
//   - t: the test, whose end stops the fake Google.
//   - src: the source the adds and the edits return.
//
// Returns:
//   - *YouTube: the manager.
func NewYouTube(t *testing.T, src *source.Connection) *YouTube {
	t.Helper()

	return &YouTube{
		Source: *src, Err: nil, StartErr: nil, API: googletest.New(t, nickChannel()),
		Tools: BoardToolchain(), calls: nil, Hold: false, mu: sync.Mutex{},
	}
}

// Browsers returns the boards' browsers. It records nothing, since every dialog that checks yt-dlp
// asks for them too.
//
// Returns:
//   - []browsers.Found: the browsers.
//   - error: nil.
func (*YouTube) Browsers(context.Context) ([]browsers.Found, error) {
	return BoardBrowsers(), nil
}

// Called returns the calls so far by one a line.
//
// Returns:
//   - string: the calls.
func (f *YouTube) Called() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return strings.Join(f.calls, "\n")
}

// Kept records the call with the key and returns the board's client ID, or Err.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - secrets.Secret: the client ID.
//   - error: Err.
func (f *YouTube) Kept(_ context.Context, key, _ string) (secrets.Secret, error) {
	f.record("client " + key)

	if f.Err != nil {
		return secrets.Secret{}, f.Err
	}

	return secrets.New(BoardClientID), nil
}

// Probe records the call and returns Tools.
//
// Returns:
//   - toolchain.Toolchain: Tools.
func (f *YouTube) Probe(context.Context) toolchain.Toolchain {
	f.record("probe")

	return f.Tools
}

// add finishes the sign-in, waiting while held, and records the add.
//
// It returns Source, or Err.
//
// Parameters:
//   - ctx: bounds the wait, and ends a held one.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: Source.
//   - signin.Result: what the sign-in found.
//   - error: Err, the wait's failure, or the end of a held wait.
func (f *YouTube) add(
	ctx context.Context, _, _ string, flow signin.Flow,
) (source.Connection, signin.Result, error) {
	return f.finish(ctx, flow, func(started *youtubeFlow) string { return started.add })
}

// begin records a Google sign-in's start with the client in gives, and starts the sign-in of method
// with the fake's client against the fake Google.
//
// Parameters:
//   - ctx: bounds the start.
//   - method: the sign-in method.
//   - in: the cookies and the client.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: StartErr for a Google sign-in, or the kind's refusal.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *YouTube) begin(ctx context.Context, _, method string, in *signin.Inputs) (signin.Flow, error) {
	if method == signin.MethodGoogle {
		f.record("start " + in.Secrets[signin.FieldClientID].Reveal() + " " +
			in.Secrets[signin.FieldClientSecret].Reveal())
	}

	return f.signIn(ctx, method, in)
}

// beginAgain records the start with the client in gives, or else the key.
//
// It starts a Google sign-in with the fake's client against the fake Google.
//
// Parameters:
//   - ctx: bounds the start.
//   - key: the source's key.
//   - method: the sign-in method.
//   - in: the cookies and the client, or none to use the client the source keeps.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: StartErr, or the kind's refusal.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *YouTube) beginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error) {
	if in.HasSecret() {
		f.record("start " + in.Secrets[signin.FieldClientID].Reveal() + " " +
			in.Secrets[signin.FieldClientSecret].Reveal())
	} else {
		f.record("again " + key)
	}

	return f.signIn(ctx, method, in)
}

// edit records the call with the key, the name, and a summary of the sign-in after the edit.
//
// It returns Source, or Err.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//   - in: the edit.
//
// Returns:
//   - source.Connection: Source.
//   - error: Err, or the kind's refusal of the edit.
func (f *YouTube) edit(_ context.Context, key, name, _ string, in *signin.Inputs) (source.Connection, error) {
	kept := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindYouTube, Name: "", URL: "", User: "", Server: "", Extra: nil,
		Fields: []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken},
		ID:     0, Revision: 0, Since: time.Time{}, InSearch: true,
	}

	edited, err := f.kind().Revise(&kept, in)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // The fake hands back the kind's refusal.
	}

	login, err := youtubelogin.Of(&edited)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // The fake hands back the kind's refusal.
	}

	f.record("edit " + key + " " + name + " " + login.Summary())

	return f.Source, f.Err
}

// editSignIn finishes the sign-in, waiting while held.
//
// It records the edit with the key, the name, and the cookies beside the Google account, and
// returns Source, or Err.
//
// Parameters:
//   - ctx: bounds the wait, and ends a held one.
//   - key: the source's key.
//   - name: the new name.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: Source.
//   - error: Err, the wait's failure, or the end of a held wait.
func (f *YouTube) editSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error) {
	conn, _, err := f.finish(ctx, flow, func(started *youtubeFlow) string {
		return "edit google " + key + " " + name + started.cookies
	})

	return conn, err
}

// finish finishes a sign-in the fake started, waiting while held. Then it records the call and
// returns Source, or Err.
//
// Parameters:
//   - ctx: bounds the wait, and ends a held one.
//   - flow: the sign-in.
//   - call: names the call's record from the sign-in.
//
// Returns:
//   - source.Connection: Source.
//   - signin.Result: what the sign-in found.
//   - error: Err, [signin.ErrFlowDone] for a sign-in the fake did not start, the wait's failure,
//     or the end of a held wait.
func (f *YouTube) finish(
	ctx context.Context, flow signin.Flow, call func(started *youtubeFlow) string,
) (source.Connection, signin.Result, error) {
	defer func() { _ = flow.Close() }()

	started, ok := flow.(*youtubeFlow)
	if !ok {
		return source.Connection{}, signin.Result{}, signin.ErrFlowDone
	}

	f.record(call(started))

	if f.Hold {
		<-ctx.Done()

		//nolint:wrapcheck // A held wait ends as its context does.
		return source.Connection{}, signin.Result{}, context.Cause(ctx)
	}

	found, err := signin.Finish(ctx, started)
	if err != nil {
		//nolint:wrapcheck // The fake hands back the wait's failure, as the manager does.
		return source.Connection{}, signin.Result{}, err
	}

	return f.Source, found, f.Err
}

// kind returns the YouTube kind on a computer with yt-dlp, whose runs all fail, or without it, as Tools
// says.
//
// Returns:
//   - youtube.Kind: the kind.
func (f *YouTube) kind() youtube.Kind {
	runner := ytdlptest.Idle()
	if f.Tools.Health() == toolchain.Missing {
		runner = ytdlptest.Missing()
	}

	return youtube.Kind{Ytdlp: runner, Ends: youtube.Endpoints{YouTube: "", Google: "", LoopbackMedia: false}}
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *YouTube) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// signIn starts the sign-in of method against the fake Google with the fake's own client, and keeps
// what its finish records.
//
// Parameters:
//   - ctx: bounds the start.
//   - method: the sign-in method.
//   - in: the cookies.
//
// Returns:
//   - signin.Flow: the sign-in, a *youtubeFlow, or nil on a failure.
//   - error: StartErr for a Google sign-in, or the kind's refusal.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *YouTube) signIn(ctx context.Context, method string, in *signin.Inputs) (signin.Flow, error) {
	if method == signin.MethodGoogle && f.StartErr != nil {
		return nil, f.StartErr
	}

	given := &signin.Inputs{Text: in.Text, Secrets: map[string]secrets.Secret{
		signin.FieldClientID:     secrets.New(googletest.ClientID),
		signin.FieldClientSecret: secrets.New(googletest.ClientSecret),
	}, SignInAgain: false}

	flow, err := f.kind().Begin(ctx, method, given, nil, nil, f.API.Client())
	if err != nil {
		return nil, err //nolint:wrapcheck // The fake hands back the kind's refusal.
	}

	if method == signin.MethodCookies {
		// The kind's own step runs yt-dlp.
		flow = signin.Once(func(context.Context) (signin.Result, error) { return signin.Result{}, nil })
	}

	cookies := ""

	if browser := in.Text[youtubelogin.FieldBrowser]; browser != "" {
		cookies = " " + browsers.Cookies{Browser: browser, Profile: in.Text[youtubelogin.FieldProfile]}.Spec()
	}

	add := map[string]string{
		signin.MethodNone: "anonymous", signin.MethodCookies: "cookies" + cookies,
		signin.MethodGoogle: "google" + cookies,
	}[method]

	return &youtubeFlow{Flow: flow, add: add, cookies: cookies}, nil
}

// signInAgain finishes the sign-in, waiting while held, and records the call with the key.
//
// It returns Source, or Err.
//
// Parameters:
//   - ctx: bounds the wait, and ends a held one.
//   - key: the source's key.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: Source.
//   - error: Err, the wait's failure, or the end of a held wait.
func (f *YouTube) signInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	conn, _, err := f.finish(ctx, flow, func(*youtubeFlow) string { return "relink " + key })

	return conn, err
}
