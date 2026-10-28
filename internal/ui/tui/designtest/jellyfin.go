// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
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
	Conn source.Connection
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
//   - source.Connection: the connection.
func JellyfinConn() source.Connection {
	return ServerConn(accounts.KindJellyfin+":5", "Jellyfin", accounts.KindJellyfin)
}

// Add records the call and finishes the sign-in, then returns Conn, or Err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: Conn.
//   - signin.Result: an empty result.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) Add(ctx context.Context, _ string, flow signin.Flow) (source.Connection, signin.Result, error) {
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
//   - source.Connection: Conn.
//   - error: Err.
func (f *Jellyfin) Edit(_ context.Context, key, name, _ string, in *signin.Inputs) (source.Connection, error) {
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
//   - source.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) EditSignIn(ctx context.Context, key, _ string, flow signin.Flow) (source.Connection, error) {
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
//   - source.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	return f.finish(ctx, "relink "+key, flow)
}

// Test records the call and finds a server that does not count its albums, or returns Err. The
// Jellyfin dialogs offer no Test, so only a dialog that asks for one reaches it.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//   - method: the sign-in method.
//   - _: unused.
//
// Returns:
//   - signin.Result: a server of no album count.
//   - error: Err.
func (f *Jellyfin) Test(_ context.Context, _, method string, _ *signin.Inputs) (signin.Result, error) {
	f.record("test " + method)

	return unknownResult(), f.Err
}

// TestEdit records the call and finds a server that does not count its albums, or returns Err,
// as Test does.
//
// Parameters:
//   - _: unused.
//   - key: the server's key.
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - signin.Result: a server of no album count.
//   - error: Err.
func (f *Jellyfin) TestEdit(_ context.Context, key, _ string, _ *signin.Inputs) (signin.Result, error) {
	f.record("test-edit " + key)

	return unknownResult(), f.Err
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
//   - source.Connection: Conn.
//   - error: Err, or the end of a held wait.
func (f *Jellyfin) finish(ctx context.Context, call string, flow signin.Flow) (source.Connection, error) {
	f.record(call)

	_, err := signin.Finish(ctx, flow)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // A held wait ends as its context does.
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

		return signin.Prompt{Listening: nil, Paste: nil, Code: BoardQuickCode, URL: "", Redirect: "", Expires: 0}, nil
	}

	if j.quick && j.fake.Hold {
		<-ctx.Done()

		return nil, ctx.Err() //nolint:wrapcheck // A held wait ends as its context does.
	}

	return signin.Done{Result: signin.Result{}}, nil
}

// unknownResult returns what a test of the fake finds: a server that does not count its albums.
//
// Returns:
//   - signin.Result: the result.
func unknownResult() signin.Result {
	return signin.Result{
		Secrets: nil, Extra: nil, Name: "", URL: "", User: "", Software: "", Summary: "", Albums: signin.UnknownCount,
	}
}
