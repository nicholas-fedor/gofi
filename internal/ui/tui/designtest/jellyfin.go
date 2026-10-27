// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
)

// Jellyfin is a manager of Jellyfin servers whose Quick Connect sign-ins show the board's code
// and whose adds and edits answer from memory. A held wait for approval lasts until its context
// ends.
type Jellyfin struct {
	// Err fails every add, edit and sign-in when set.
	Err error
	// Calls records each call, as its name, then the key or user, then the password.
	Calls []string
	// Conn is what the adds and edits return.
	Conn accounts.Connection
	// mu guards Calls.
	mu sync.Mutex
	// Hold makes the waits for approval last until their context ends.
	Hold bool
}

// jellyfinFlow is a sign-in of the fake: a password's one step, or Quick Connect's code and then
// its wait for approval.
type jellyfinFlow struct {
	// fake holds the wait while held.
	fake *Jellyfin
	// prompted reports whether the code was handed out.
	prompted bool
	// quick reports whether the sign-in is by Quick Connect.
	quick bool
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

// NewJellyfin returns a manager of Jellyfin servers that answers from memory.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Jellyfin: the manager.
func NewJellyfin(t *testing.T) *Jellyfin {
	t.Helper()

	return &Jellyfin{Err: nil, Conn: JellyfinConn(), Calls: nil, Hold: false, mu: sync.Mutex{}}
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

// Add records the call and finishes the sign-in, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - flow: the sign-in.
//
// Returns:
//   - accounts.Connection: Conn.
//   - signin.Result: an empty result.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) Add(ctx context.Context, _ string, flow signin.Flow) (accounts.Connection, signin.Result, error) {
	conn, err := f.finish(ctx, "add", flow)

	return conn, signin.Result{}, err
}

// Begin records the start, as start for Quick Connect or as the user and password, and starts a
// sign-in.
//
// Parameters:
//   - method: the sign-in method.
//   - in: the address, or the user and password.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: nil.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *Jellyfin) Begin(_ context.Context, _, method string, in *signin.Inputs) (signin.Flow, error) {
	if method == jellyfin.MethodQuickConnect {
		f.record("start")
	} else {
		f.record("password " + in.Text[signin.FieldUser] + " " + in.Secrets[signin.FieldPassword].Reveal())
	}

	return &jellyfinFlow{fake: f, prompted: false, quick: method == jellyfin.MethodQuickConnect}, nil
}

// BeginAgain records the start with the server's key, and starts a sign-in.
//
// Parameters:
//   - key: the server's key.
//   - method: the sign-in method.
//   - in: the address, or the user and password.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: nil.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *Jellyfin) BeginAgain(_ context.Context, key, method string, in *signin.Inputs) (signin.Flow, error) {
	if method == jellyfin.MethodQuickConnect {
		f.record("start-again " + key)
	} else {
		f.record("password-again " + key + " " + in.Text[signin.FieldUser] + " " +
			in.Secrets[signin.FieldPassword].Reveal())
	}

	return &jellyfinFlow{fake: f, prompted: false, quick: method == jellyfin.MethodQuickConnect}, nil
}

// Edit records the edit, with the user and password when it gives one, and returns Conn, or Err.
//
// Parameters:
//   - key: the server's key.
//   - name: the new name.
//   - in: the address, or the address, the user and the password.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err.
func (f *Jellyfin) Edit(_ context.Context, key, name, _ string, in *signin.Inputs) (accounts.Connection, error) {
	if in.HasSecret() {
		f.record("edit-password " + key + " " + in.Text[signin.FieldUser] + " " +
			in.Secrets[signin.FieldPassword].Reveal())
	} else {
		f.record("edit " + key + " " + name)
	}

	return f.Conn, f.Err
}

// EditSignIn records the call and finishes the sign-in, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the server's key.
//   - flow: the sign-in.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) EditSignIn(ctx context.Context, key, _ string, flow signin.Flow) (accounts.Connection, error) {
	return f.finish(ctx, "edit-quick "+key, flow)
}

// SignInAgain records the call and finishes the sign-in, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the server's key.
//   - flow: the sign-in.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) SignInAgain(ctx context.Context, key string, flow signin.Flow) (accounts.Connection, error) {
	return f.finish(ctx, "relink "+key, flow)
}

// finish records a call and finishes the sign-in, which waits while held, then returns Conn, or
// Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - call: the call's record.
//   - flow: the sign-in.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) finish(ctx context.Context, call string, flow signin.Flow) (accounts.Connection, error) {
	f.record(call)

	_, err := signin.Finish(ctx, flow)
	if err != nil {
		return accounts.Connection{}, err //nolint:wrapcheck // A held wait ends as its context does.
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

	f.Calls = append(f.Calls, strings.TrimSpace(call))
}

// Close does nothing.
//
// Returns:
//   - error: nil.
func (*jellyfinFlow) Close() error {
	return nil
}

// Next hands out the board's code first for Quick Connect, then waits while the fake holds, then
// finishes.
//
// Parameters:
//   - ctx: ends a held wait.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the board's code, then [signin.Done].
//   - error: the end of a held wait.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (j *jellyfinFlow) Next(ctx context.Context) (signin.Step, error) {
	if j.quick && !j.prompted {
		j.prompted = true

		return signin.Prompt{Code: BoardQuickCode, URL: "", Expires: 0}, nil
	}

	if j.quick && j.fake.Hold {
		<-ctx.Done()

		return nil, ctx.Err() //nolint:wrapcheck // A held wait ends as its context does.
	}

	return signin.Done{Result: signin.Result{}}, nil
}
