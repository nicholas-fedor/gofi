// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// fakeJellyfin is a Jellyfin adder whose sign-ins start against a fake Quick Connect server and
// whose adds answer from memory. A held wait lasts until its context ends.
type fakeJellyfin struct {
	// err fails every add and sign-in when set.
	err error
	// server is the fake Quick Connect server the sign-ins start against.
	server *httptest.Server
	// conn is what the adds return.
	conn accounts.Connection
	// calls records each call, as its name, then the key or user, then the password.
	calls []string
	// hold makes the waits for approval last until their context ends.
	hold bool
	// mu guards calls.
	mu sync.Mutex
}

// fakePlex is a Plex linker whose sign-ins start against a fake plex.tv and whose adds answer
// from memory. A held wait lasts until its context ends.
type fakePlex struct {
	// err fails every wait when set.
	err error
	// fake is the fake plex.tv the sign-ins start against.
	fake *plextest.Fake
	// conn is what the adds return.
	conn accounts.Connection
	// choices are what the waits return.
	choices []plex.Resource
	// calls records each call, as its name, then the key or the server.
	calls []string
	// hold makes the waits for approval last until their context ends.
	hold bool
	// mu guards calls.
	mu sync.Mutex
}

// The board's Quick Connect code and the address of its server.
const (
	// boardQuickCode is the code the Quick Connect board shows.
	boardQuickCode = "482193"
	// boardJellyfinURL is the address the Quick Connect board shows.
	boardJellyfinURL = "https://jellyfin.home.lan"
	// boardPlexLeft is how long the Link Plex board's code has left.
	boardPlexLeft = 14*time.Minute + 32*time.Second
)

// The fakes stand in for the admin.
var (
	_ JellyfinAdder = (*fakeJellyfin)(nil)
	_ PlexLinker    = (*fakePlex)(nil)
)

// AddJellyfin records the call and waits, then returns conn, or err.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: err, or the end of a held wait.
func (f *fakeJellyfin) AddJellyfin(ctx context.Context, _ *jellyfin.QuickConnect) (accounts.Connection, error) {
	return f.finish(ctx, "add")
}

// AddJellyfinPassword records the call and returns conn, or err.
//
// Parameters:
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: err.
func (f *fakeJellyfin) AddJellyfinPassword(
	_ context.Context, _, user string, password secrets.Secret,
) (accounts.Connection, error) {
	f.record("password " + user + " " + password.Reveal())

	return f.conn, f.err
}

// RelinkJellyfin records the call and waits, then returns conn, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the server's key.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: err, or the end of a held wait.
func (f *fakeJellyfin) RelinkJellyfin(
	ctx context.Context, key string, _ *jellyfin.QuickConnect,
) (accounts.Connection, error) {
	return f.finish(ctx, "relink "+key)
}

// RelinkJellyfinPassword records the call and returns conn, or err.
//
// Parameters:
//   - key: the server's key.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: err.
func (f *fakeJellyfin) RelinkJellyfinPassword(
	_ context.Context, key, _, user string, password secrets.Secret,
) (accounts.Connection, error) {
	f.record("relink-password " + key + " " + user + " " + password.Reveal())

	return f.conn, f.err
}

// StartJellyfin starts a real sign-in against the fake server.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *jellyfin.QuickConnect: the sign-in.
//   - error: the call failure.
func (f *fakeJellyfin) StartJellyfin(ctx context.Context, _ string) (*jellyfin.QuickConnect, error) {
	f.record("start")

	return jellyfin.StartQuickConnect(ctx, f.server.URL, "dev-1", httpx.NewClient())
}

// finish records a call, waits while held, and returns conn, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - call: the call's record.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: err, or the end of a held wait.
func (f *fakeJellyfin) finish(ctx context.Context, call string) (accounts.Connection, error) {
	f.record(call)

	if f.hold {
		<-ctx.Done()

		return accounts.Connection{}, ctx.Err()
	}

	return f.conn, f.err
}

// record records a call.
//
// Parameters:
//   - call: the call's record.
func (f *fakeJellyfin) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// AddPlex records the server and returns conn.
//
// Parameters:
//   - server: the server.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: nil.
func (f *fakePlex) AddPlex(_ context.Context, _ *plex.Link, server *plex.Resource) (accounts.Connection, error) {
	f.record("add " + server.Name)

	return f.conn, nil
}

// RelinkPlex records the key and returns conn.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - accounts.Connection: conn.
//   - error: nil.
func (f *fakePlex) RelinkPlex(_ context.Context, key string, _ *plex.Link) (accounts.Connection, error) {
	f.record("relink " + key)

	return f.conn, nil
}

// StartPlex starts a real sign-in against the fake plex.tv.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *plex.Link: the sign-in.
//   - error: the call failure.
func (f *fakePlex) StartPlex(ctx context.Context) (*plex.Link, error) {
	f.record("start")

	return plex.StartLink(ctx, httpx.NewClient(), f.fake.URL(), "client-1")
}

// WaitPlex records the call, waits while held, and returns choices, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//
// Returns:
//   - []plex.Resource: choices.
//   - error: err, or the end of a held wait.
func (f *fakePlex) WaitPlex(ctx context.Context, _ *plex.Link) ([]plex.Resource, error) {
	f.record("wait")

	if f.hold {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	return f.choices, f.err
}

// record records a call.
//
// Parameters:
//   - call: the call's record.
func (f *fakePlex) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// quickConnectServer starts a fake Jellyfin whose Quick Connect gives the board's code, closed
// when the test ends.
func quickConnectServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/QuickConnect/Enabled":
			_, _ = w.Write([]byte("true"))
		case "/QuickConnect/Initiate":
			_, _ = w.Write([]byte(`{"Secret":"qc-1","Code":"` + boardQuickCode + `"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

// newFakeJellyfin returns a Jellyfin adder over a fake Quick Connect server.
func newFakeJellyfin(t *testing.T) *fakeJellyfin {
	t.Helper()

	return &fakeJellyfin{
		err: nil, server: quickConnectServer(t), conn: jellyfinConn(), calls: nil, hold: false, mu: sync.Mutex{},
	}
}

// newFakePlex returns a Plex linker over a fake plex.tv whose account has the one server Den.
func newFakePlex(t *testing.T) *fakePlex {
	t.Helper()

	return &fakePlex{
		err: nil, fake: plextest.New(t, 0, [2]int{1, 0}), conn: plexConn(),
		choices: []plex.Resource{{Name: plextest.ServerName}}, calls: nil, hold: false, mu: sync.Mutex{},
	}
}

// jellyfinConn returns the connection of the Jellyfin server the fakes add.
func jellyfinConn() accounts.Connection {
	conn := accounts.Connection{Server: nil, Err: nil}
	conn.Acct.ID, conn.Acct.Kind, conn.Acct.Name, conn.Acct.Server = 5, accounts.KindJellyfin, "Jellyfin", "jellyfin"
	conn.Acct.InSearch = true

	return conn
}

// plexConn returns the connection of the Plex server the fakes add.
func plexConn() accounts.Connection {
	conn := accounts.Connection{Server: nil, Err: nil}
	conn.Acct.ID, conn.Acct.Kind, conn.Acct.Name, conn.Acct.Server = 6, accounts.KindPlex, "Plex", accounts.KindPlex
	conn.Acct.InSearch = true

	return conn
}

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows: the server's
// address, and the code waiting for approval, with the focus on Use password.
func jellyfinBoard(t *testing.T) *jellyfinDialog {
	t.Helper()

	adder := newFakeJellyfin(t)
	adder.hold = true

	d := newJellyfinDialog(&jellyfinDeps{
		parent: t.Context(), adder: adder, run: testRun(t), src: nil, details: serverDetails{url: "", user: ""},
	})
	d.url = form.NewInput(boardJellyfinURL)
	d.focus.At = jellyfinUsePasswordControl

	start := d.start()
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, d.qc)

	t.Cleanup(d.Release)

	return d
}

// plexBoard returns the Link Plex dialog its board shows: the code waiting for approval with
// 14:32 left by designNow, and the focus on Copy link.
func plexBoard(t *testing.T) *plexDialog {
	t.Helper()

	linker := newFakePlex(t)
	linker.hold = true

	d := newPlexDialog(t.Context(), linker, testRun(t), designNow, "")

	_, _, ok := d.Land(d.start()())
	require.True(t, ok)
	require.Equal(t, plexWaiting, d.phase)

	d.expires = designNow().Add(boardPlexLeft)

	t.Cleanup(d.Release)

	return d
}
