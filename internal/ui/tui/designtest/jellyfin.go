// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// Jellyfin is a Jellyfin adder and editor whose sign-ins start against a fake Quick Connect
// server and whose adds and edits answer from memory. A held wait lasts until its context ends.
type Jellyfin struct {
	// Err fails every add, edit and sign-in when set.
	Err error
	// Server is the fake Quick Connect server the sign-ins start against.
	Server *httptest.Server
	// Calls records each call, as its name, then the key or user, then the password.
	Calls []string
	// Conn is what the adds and edits return.
	Conn accounts.Connection
	// mu guards Calls.
	mu sync.Mutex
	// Hold makes the waits for approval last until their context ends.
	Hold bool
}

// The board's Quick Connect code and the address of its server.
const (
	// BoardQuickCode is the code the Quick Connect board shows.
	BoardQuickCode = "482193"
	// BoardJellyfinURL is the address the Quick Connect board shows.
	BoardJellyfinURL = "https://jellyfin.home.lan"
	// jellyfinID is the account number of the Jellyfin server the fakes add.
	jellyfinID = 5
)

// NewJellyfin returns a Jellyfin adder over a fake Quick Connect server.
//
// Parameters:
//   - t: the test, which closes the server as it ends.
//
// Returns:
//   - *Jellyfin: the adder.
func NewJellyfin(t *testing.T) *Jellyfin {
	t.Helper()

	return &Jellyfin{
		Err: nil, Server: QuickConnectServer(t), Conn: JellyfinConn(), Calls: nil, Hold: false, mu: sync.Mutex{},
	}
}

// QuickConnectServer starts a fake Jellyfin whose Quick Connect gives the board's code, closed
// when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *[httptest.Server]: the server.
func QuickConnectServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		resp.Header().Set("Content-Type", "application/json")

		switch req.URL.Path {
		case "/QuickConnect/Enabled":
			_, _ = resp.Write([]byte("true")) //nolint:errcheck // The client side of the test reports a failed write.
		case "/QuickConnect/Initiate":
			//nolint:errcheck // The client side of the test reports a failed write.
			_, _ = resp.Write([]byte(`{"Secret":"qc-1","Code":"` + BoardQuickCode + `"}`))
		default:
			http.NotFound(resp, req)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

// JellyfinConn returns the connection of the Jellyfin server the fakes add.
//
// Returns:
//   - accounts.Connection: the connection.
func JellyfinConn() accounts.Connection {
	var conn accounts.Connection

	conn.Acct.ID, conn.Acct.Kind = jellyfinID, accounts.KindJellyfin
	conn.Acct.Name, conn.Acct.Server = "Jellyfin", "jellyfin"
	conn.Acct.InSearch = true

	return conn
}

// AddJellyfin records the call and waits while held, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) AddJellyfin(ctx context.Context, _ *jellyfin.QuickConnect) (accounts.Connection, error) {
	return f.finish(ctx, "add")
}

// AddJellyfinPassword records the call and returns Conn, or Err.
//
// Parameters:
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err.
func (f *Jellyfin) AddJellyfinPassword(
	_ context.Context, _, user string, password secrets.Secret,
) (accounts.Connection, error) {
	f.record("password " + user + " " + password.Reveal())

	return f.Conn, f.Err
}

// EditJellyfin records the call and returns Conn, or Err.
//
// Parameters:
//   - key: the server's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err.
func (f *Jellyfin) EditJellyfin(_ context.Context, key, name, _ string) (accounts.Connection, error) {
	f.record("edit " + key + " " + name)

	return f.Conn, f.Err
}

// EditJellyfinPassword records the call and returns Conn, or Err.
//
// Parameters:
//   - key: the server's key.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err.
func (f *Jellyfin) EditJellyfinPassword(
	_ context.Context, key, _, _, user string, password secrets.Secret,
) (accounts.Connection, error) {
	f.record("edit-password " + key + " " + user + " " + password.Reveal())

	return f.Conn, f.Err
}

// EditJellyfinQuick records the call and waits while held, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the server's key.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) EditJellyfinQuick(
	ctx context.Context, key, _ string, _ *jellyfin.QuickConnect,
) (accounts.Connection, error) {
	return f.finish(ctx, "edit-quick "+key)
}

// RelinkJellyfin records the call and waits while held, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the server's key.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) RelinkJellyfin(
	ctx context.Context, key string, _ *jellyfin.QuickConnect,
) (accounts.Connection, error) {
	return f.finish(ctx, "relink "+key)
}

// RelinkJellyfinPassword records the call and returns Conn, or Err.
//
// Parameters:
//   - key: the server's key.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err.
func (f *Jellyfin) RelinkJellyfinPassword(
	_ context.Context, key, _, user string, password secrets.Secret,
) (accounts.Connection, error) {
	f.record("relink-password " + key + " " + user + " " + password.Reveal())

	return f.Conn, f.Err
}

// StartJellyfin starts a real sign-in against the fake server.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - *jellyfin.QuickConnect: the sign-in.
//   - error: the call failure.
func (f *Jellyfin) StartJellyfin(ctx context.Context, _ string) (*jellyfin.QuickConnect, error) {
	f.record("start")

	//nolint:wrapcheck // The fake hands back the client's failure, as the manager does.
	return jellyfin.StartQuickConnect(ctx, f.Server.URL, "dev-1", httpx.NewClient())
}

// StartJellyfinEdit starts a real sign-in against the fake server, as the device of the server
// with key.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the server's key.
//
// Returns:
//   - *jellyfin.QuickConnect: the sign-in.
//   - error: the call failure.
func (f *Jellyfin) StartJellyfinEdit(ctx context.Context, key, _ string) (*jellyfin.QuickConnect, error) {
	f.record("start-edit " + key)

	//nolint:wrapcheck // The fake hands back the client's failure, as the manager does.
	return jellyfin.StartQuickConnect(ctx, f.Server.URL, "dev-1", httpx.NewClient())
}

// finish records a call, waits while held, and returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - call: the call's record.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) finish(ctx context.Context, call string) (accounts.Connection, error) {
	f.record(call)

	if f.Hold {
		<-ctx.Done()

		var none accounts.Connection

		return none, ctx.Err() //nolint:wrapcheck // A held wait ends as its context does.
	}

	return f.Conn, f.Err
}

// record records a call.
//
// Parameters:
//   - call: the call's record.
func (f *Jellyfin) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Calls = append(f.Calls, call)
}
