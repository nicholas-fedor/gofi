// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// SoundCloud starts real sign-ins against a fake SoundCloud, each listening on a free loopback
// port, waits for them as the manager does, and records its calls. It adds and signs in to the
// source Source names, of the type the TUI lists sources as.
type SoundCloud[S any] struct {
	// Source is the source the adds and sign-ins hand back.
	Source S
	// StartErr fails the starts.
	StartErr error
	// AddErr fails the adds after the wait, and the renames.
	AddErr error
	// Fake is the fake SoundCloud the sign-ins reach.
	Fake *soundcloudtest.Fake
	// Listen is the address the sign-ins listen on.
	Listen string
	// calls lists the calls, in order.
	calls []string
	// links are the sign-ins started.
	links []*soundcloud.Link
	// mu guards calls and links.
	mu sync.Mutex
}

// NewSoundCloud returns an adder against a fresh fake SoundCloud, whose sign-ins listen on a free
// port, and which adds src. The sign-ins it started stop listening as the test ends.
//
// Parameters:
//   - t: the test.
//   - src: the source the adds and sign-ins hand back.
//
// Returns:
//   - *SoundCloud: the adder.
func NewSoundCloud[S any](t *testing.T, src S) *SoundCloud[S] {
	t.Helper()

	fake := &SoundCloud[S]{
		Source: src, StartErr: nil, AddErr: nil, Fake: soundcloudtest.New(t, nil), Listen: "127.0.0.1:0",
		calls: nil, links: nil, mu: sync.Mutex{},
	}

	t.Cleanup(func() {
		fake.mu.Lock()
		defer fake.mu.Unlock()

		for _, link := range fake.links {
			_ = link.Close()
		}
	})

	return fake
}

// AddSoundCloud waits for the sign-in, then hands back Source, or AddErr.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//
// Returns:
//   - S: Source.
//   - error: the wait's failure, or AddErr.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *SoundCloud[S]) AddSoundCloud(ctx context.Context, link *soundcloud.Link) (S, error) {
	err := link.Wait(ctx)
	if err != nil {
		var none S

		return none, err //nolint:wrapcheck // The fake hands back the wait's failure, as the manager does.
	}

	f.record("add " + link.User())

	return f.Source, f.AddErr
}

// Called returns the calls so far.
//
// Returns:
//   - []string: the calls, in order.
func (f *SoundCloud[S]) Called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// Links returns the sign-ins started so far.
//
// Returns:
//   - []*soundcloud.Link: the sign-ins, in order.
func (f *SoundCloud[S]) Links() []*soundcloud.Link {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]*soundcloud.Link(nil), f.links...)
}

// RelinkSoundCloud waits for the sign-in, then hands back Source, or AddErr.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - link: the sign-in.
//
// Returns:
//   - S: Source.
//   - error: the wait's failure, or AddErr.
//
//nolint:ireturn // S is the type the TUI lists sources as, which the fake hands back as it is.
func (f *SoundCloud[S]) RelinkSoundCloud(ctx context.Context, key string, link *soundcloud.Link) (S, error) {
	err := link.Wait(ctx)
	if err != nil {
		var none S

		return none, err //nolint:wrapcheck // The fake hands back the wait's failure, as the manager does.
	}

	f.record("relink " + key)

	return f.Source, f.AddErr
}

// RenameSoundCloud records the rename and hands back the account under its new name.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Account: the account under name.
//   - error: AddErr.
func (f *SoundCloud[S]) RenameSoundCloud(_ context.Context, key, name string) (accounts.Account, error) {
	f.record("rename " + key + " " + name)

	var acct accounts.Account

	acct.Kind, acct.Name, acct.InSearch = accounts.KindSoundCloud, name, true

	return acct, f.AddErr
}

// StartSoundCloud starts a sign-in with the app on Listen, against the fake.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *soundcloud.Link: the sign-in.
//   - error: StartErr, or the start's failure.
func (f *SoundCloud[S]) StartSoundCloud(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error) {
	f.record("start " + id.Reveal())

	return f.start(ctx, id, secret)
}

// StartSoundCloudAgain starts a sign-in with the fake's own app, as a source keeps it.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - key: the source's key.
//
// Returns:
//   - *soundcloud.Link: the sign-in.
//   - error: StartErr, or the start's failure.
func (f *SoundCloud[S]) StartSoundCloudAgain(ctx context.Context, key string) (*soundcloud.Link, error) {
	f.record("start again " + key)

	return f.start(ctx, secrets.New(soundcloudtest.ClientID), secrets.New(soundcloudtest.ClientSecret))
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *SoundCloud[S]) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// start starts a sign-in on Listen and keeps it.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *soundcloud.Link: the sign-in.
//   - error: StartErr, or the start's failure.
func (f *SoundCloud[S]) start(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error) {
	if f.StartErr != nil {
		return nil, f.StartErr
	}

	link, err := soundcloud.StartAt(ctx, f.Fake.Client(), id, secret, f.Listen)
	if err != nil {
		return nil, err //nolint:wrapcheck // The fake hands back the start's failure, as the manager does.
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.links = append(f.links, link)

	return link, nil
}

// Authorized opens a sign-in's link as the browser does, against the fake, without following
// the redirect, and returns the address the browser would end on.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in.
//
// Returns:
//   - string: the redirect address with the code and the state.
func Authorized(t *testing.T, fake *soundcloudtest.Fake, link *soundcloud.Link) string {
	t.Helper()

	browser := &http.Client{
		Transport:     fake.Client().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link.URL(), http.NoBody)
	require.NoError(t, err)

	resp, err := browser.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	location := resp.Header.Get("Location")
	require.NotEmpty(t, location, "the sign-in page sends the browser back")

	return location
}

// ApproveInBrowser opens a sign-in's link and follows its redirect to gofi's listener, as the
// browser does on the same computer.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in.
func ApproveInBrowser(t *testing.T, fake *soundcloudtest.Fake, link *soundcloud.Link) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, Authorized(t, fake, link), http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

// ApprovedWait runs a sign-in's wait while the browser opens its link and follows its redirect
// to gofi's listener, which serves the browser only while the wait runs, and returns what the
// wait delivers.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in.
//   - wait: the wait's command.
//
// Returns:
//   - tea.Msg: the wait's outcome.
//
//nolint:ireturn // The wait delivers a message, of whatever type its outcome is.
func ApprovedWait(t *testing.T, fake *soundcloudtest.Fake, link *soundcloud.Link, wait tea.Cmd) tea.Msg {
	t.Helper()

	waited := make(chan tea.Msg, 1)

	go func() { waited <- wait() }()

	ApproveInBrowser(t, fake, link)

	return <-waited
}

// Listening reports whether something accepts connections on a redirect address's port.
//
// Parameters:
//   - t: the test.
//   - redirect: the redirect address.
//
// Returns:
//   - bool: whether a connection opens.
func Listening(t *testing.T, redirect string) bool {
	t.Helper()

	parsed, err := url.Parse(redirect)
	require.NoError(t, err)

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", parsed.Host)
	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}
