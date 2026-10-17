// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// fakeSoundCloud starts real sign-ins against a fake SoundCloud, each listening on a free
// loopback port, waits for them as the admin does, and records its calls. It adds and signs in
// to the source src names.
type fakeSoundCloud struct {
	// fake is the fake SoundCloud the sign-ins reach.
	fake *soundcloudtest.Fake
	// startErr fails the starts.
	startErr error
	// addErr fails the adds after the wait.
	addErr error
	// listen is the address the sign-ins listen on.
	listen string
	// src is the source the adds and sign-ins hand back.
	src Source
	// calls lists the calls, in order.
	calls []string
	// links are the sign-ins started.
	links []*soundcloud.Link
	// mu guards calls and links.
	mu sync.Mutex
}

// The fake stands in for the admin.
var _ soundcloudAdder = (*fakeSoundCloud)(nil)

// AddSoundCloud waits for the sign-in, then hands back src or addErr.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//
// Returns:
//   - Source: src.
//   - error: the wait's failure, or addErr.
func (f *fakeSoundCloud) AddSoundCloud(ctx context.Context, link *soundcloud.Link) (Source, error) {
	err := link.Wait(ctx)
	if err != nil {
		return Source{}, err
	}

	f.record("add " + link.User())

	return f.src, f.addErr
}

// RelinkSoundCloud waits for the sign-in, then hands back src.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - link: the sign-in.
//
// Returns:
//   - Source: src.
//   - error: the wait's failure, or addErr.
func (f *fakeSoundCloud) RelinkSoundCloud(ctx context.Context, key string, link *soundcloud.Link) (Source, error) {
	err := link.Wait(ctx)
	if err != nil {
		return Source{}, err
	}

	f.record("relink " + key)

	return f.src, f.addErr
}

// RenameSoundCloud records the rename and hands back the account under its new name.
//
// Parameters:
//   - _: the context.
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Account: the account under name.
//   - error: addErr.
func (f *fakeSoundCloud) RenameSoundCloud(_ context.Context, key, name string) (accounts.Account, error) {
	f.record("rename " + key + " " + name)

	return accounts.Account{Kind: accounts.KindSoundCloud, Name: name, InSearch: true}, f.addErr
}

// StartSoundCloud starts a sign-in with the app on listen, against the fake.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *soundcloud.Link: the sign-in.
//   - error: startErr, or the start's failure.
func (f *fakeSoundCloud) StartSoundCloud(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error) {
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
//   - error: startErr, or the start's failure.
func (f *fakeSoundCloud) StartSoundCloudAgain(ctx context.Context, key string) (*soundcloud.Link, error) {
	f.record("start again " + key)

	return f.start(ctx, secrets.New(soundcloudtest.ClientID), secrets.New(soundcloudtest.ClientSecret))
}

// called returns the calls so far.
//
// Returns:
//   - []string: the calls, in order.
func (f *fakeSoundCloud) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *fakeSoundCloud) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// start starts a sign-in on listen and keeps it.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *soundcloud.Link: the sign-in.
//   - error: startErr, or the start's failure.
func (f *fakeSoundCloud) start(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error) {
	if f.startErr != nil {
		return nil, f.startErr
	}

	link, err := soundcloud.StartAt(ctx, f.fake.Client(), id, secret, f.listen)
	if err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.links = append(f.links, link)

	return link, nil
}

// newFakeSoundCloud returns an adder against a fresh fake SoundCloud, whose sign-ins listen on a
// free port, and which adds the source of the SoundCloud card board.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *fakeSoundCloud: the adder.
func newFakeSoundCloud(t *testing.T) *fakeSoundCloud {
	t.Helper()

	f := &fakeSoundCloud{
		fake: soundcloudtest.New(t, nil), startErr: nil, addErr: nil, listen: "127.0.0.1:0",
		src: boardSoundCloudSource(), calls: nil, links: nil, mu: sync.Mutex{},
	}

	t.Cleanup(func() {
		f.mu.Lock()
		defer f.mu.Unlock()

		for _, link := range f.links {
			_ = link.Close()
		}
	})

	return f
}

// authorized opens a sign-in's link as the browser does, against the fake, without following
// the redirect, and returns the address the browser would end on.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in.
//
// Returns:
//   - string: the redirect address with the code and the state.
func authorized(t *testing.T, fake *soundcloudtest.Fake, link *soundcloud.Link) string {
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

// approveInBrowser opens a sign-in's link and follows its redirect to gofi's listener, as the
// browser does on the same computer.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in.
func approveInBrowser(t *testing.T, fake *soundcloudtest.Fake, link *soundcloud.Link) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, authorized(t, fake, link), http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

// approvedWait runs a sign-in's wait while the browser opens its link and follows its redirect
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
func approvedWait(t *testing.T, fake *soundcloudtest.Fake, link *soundcloud.Link, wait tea.Cmd) tea.Msg {
	t.Helper()

	waited := make(chan tea.Msg, 1)

	go func() { waited <- wait() }()

	approveInBrowser(t, fake, link)

	return <-waited
}

// listening reports whether something accepts connections on a redirect address's port.
//
// Parameters:
//   - t: the test.
//   - redirect: the redirect address.
//
// Returns:
//   - bool: whether a connection opens.
func listening(t *testing.T, redirect string) bool {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", redirectHost(redirect))
	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}

// soundcloudFormDialog returns the Add SoundCloud dialog of adder with the fake's app typed in
// and the focus on the client secret.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//
// Returns:
//   - *soundcloudDialog: the dialog.
func soundcloudFormDialog(t *testing.T, adder soundcloudAdder) *soundcloudDialog {
	t.Helper()

	d := newSoundCloudDialog(t.Context(), adder, testRun(t))
	t.Cleanup(d.Release)

	d.Paste(soundcloudtest.ClientID)
	d.Key("tab", "")
	d.Paste(soundcloudtest.ClientSecret)

	return d
}

// startedDialog returns the Add SoundCloud dialog of adder with its sign-in started and waiting,
// and the wait's command, which the test runs when it chooses.
//
// Parameters:
//   - t: the test.
//   - adder: the adder.
//
// Returns:
//   - *soundcloudDialog: the dialog.
//   - tea.Cmd: the wait, which delivers a soundcloudAddedMsg.
func startedDialog(t *testing.T, adder soundcloudAdder) (*soundcloudDialog, tea.Cmd) {
	t.Helper()

	d := soundcloudFormDialog(t, adder)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, start)

	wait, closed, ok := d.Land(start())
	require.True(t, ok)
	require.False(t, closed)
	require.NotNil(t, wait)
	require.Equal(t, soundcloudAuthorize, d.phase)

	return d, wait
}
