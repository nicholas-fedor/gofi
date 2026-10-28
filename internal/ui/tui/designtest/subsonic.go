// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Subsonic is a manager of Subsonic servers that records what it is asked and answers from
// memory, as the Add Navidrome / Subsonic board's server answers. It keeps the passwords it is
// given so the tests can check where they went.
type Subsonic struct {
	// TestErr fails Test and TestEdit when set.
	TestErr error
	// AddErr fails Add, SignInAgain and Edit when set.
	AddErr error
	// Forms records each form asked about, in order.
	Forms []SubsonicForm
	// Found is what Test, TestEdit and Add return.
	Found signin.Result
	// Conn is what Add, SignInAgain and Edit return.
	Conn source.Connection
	// mu guards Forms.
	mu sync.Mutex
}

// SubsonicForm is a form a [Subsonic] adder was asked about.
type SubsonicForm struct {
	// Password is the password.
	Password secrets.Secret
	// URL is the server address.
	URL string
	// User is the account name, or the server's key for a sign-in again.
	User string
}

// The board's server.
const (
	// boardAlbums is how many albums the board's Navidrome holds.
	boardAlbums = 2104
)

// NewSubsonic returns an adder whose logins report Navidrome 0.58 with 2,104 albums, as the Add
// Navidrome / Subsonic board shows.
//
// Returns:
//   - *Subsonic: the adder.
func NewSubsonic() *Subsonic {
	var conn source.Connection

	return &Subsonic{
		TestErr: nil, AddErr: nil, Conn: conn,
		Found: signin.Result{
			Secrets: nil, Extra: nil, Name: "Navidrome", URL: "", User: "", Software: "navidrome",
			Summary: "Navidrome 0.58", Albums: boardAlbums,
		},
		Forms: nil, mu: sync.Mutex{},
	}
}

// Add finishes the sign-in and returns Conn and Found, or AddErr.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - flow: the sign-in Begin started.
//
// Returns:
//   - source.Connection: Conn.
//   - signin.Result: Found.
//   - error: the flow's failure, or AddErr.
func (f *Subsonic) Add(ctx context.Context, _ string, flow signin.Flow) (source.Connection, signin.Result, error) {
	_, err := signin.Finish(ctx, flow)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // The fake hands back the flow's failure.
	}

	return f.Conn, f.Found, f.AddErr
}

// Begin records the form and starts a sign-in that finds Found.
//
// Parameters:
//   - in: the form.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: nil.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *Subsonic) Begin(_ context.Context, _, _ string, in *signin.Inputs) (signin.Flow, error) {
	f.record(in.Text[signin.FieldURL], in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword])

	return f.flow(), nil
}

// BeginAgain records the form, with the key as its user, and starts a sign-in that finds Found.
//
// Parameters:
//   - key: the server's key.
//   - in: the form.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: nil.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *Subsonic) BeginAgain(_ context.Context, key, _ string, in *signin.Inputs) (signin.Flow, error) {
	f.record(in.Text[signin.FieldURL], key, in.Secrets[signin.FieldPassword])

	return f.flow(), nil
}

// Edit records the edit's form, with the key as its user, and returns Conn, or AddErr.
//
// Parameters:
//   - key: the server's key.
//   - in: the address, the user and the password after the edit.
//
// Returns:
//   - source.Connection: Conn.
//   - error: AddErr.
func (f *Subsonic) Edit(_ context.Context, key, _, _ string, in *signin.Inputs) (source.Connection, error) {
	f.record(in.Text[signin.FieldURL], key, in.Secrets[signin.FieldPassword])

	return f.Conn, f.AddErr
}

// EditSignIn finishes the sign-in and returns Conn, or AddErr. A Subsonic dialog waits on no
// code, so only a dialog that does reaches it.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - _: unused.
//   - _: unused.
//   - flow: the sign-in BeginAgain started.
//
// Returns:
//   - source.Connection: Conn.
//   - error: AddErr, or the sign-in's failure.
func (f *Subsonic) EditSignIn(ctx context.Context, _, _ string, flow signin.Flow) (source.Connection, error) {
	return f.SignInAgain(ctx, "", flow)
}

// SignInAgain finishes the sign-in and returns Conn, or AddErr.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - flow: the sign-in BeginAgain started.
//
// Returns:
//   - source.Connection: Conn.
//   - error: the flow's failure, or AddErr.
func (f *Subsonic) SignInAgain(ctx context.Context, _ string, flow signin.Flow) (source.Connection, error) {
	_, err := signin.Finish(ctx, flow)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // The fake hands back the flow's failure.
	}

	return f.Conn, f.AddErr
}

// Test records the form and returns Found, or TestErr.
//
// Parameters:
//   - in: the form.
//
// Returns:
//   - signin.Result: Found.
//   - error: TestErr.
func (f *Subsonic) Test(_ context.Context, _, _ string, in *signin.Inputs) (signin.Result, error) {
	f.record(in.Text[signin.FieldURL], in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword])

	return f.Found, f.TestErr
}

// TestEdit records the edit's form, with the key as its user, and returns Found, or TestErr.
//
// Parameters:
//   - key: the server's key.
//   - in: the address, the user and the password after the edit.
//
// Returns:
//   - signin.Result: Found.
//   - error: TestErr.
func (f *Subsonic) TestEdit(_ context.Context, key, _ string, in *signin.Inputs) (signin.Result, error) {
	f.record(in.Text[signin.FieldURL], key, in.Secrets[signin.FieldPassword])

	return f.Found, f.TestErr
}

// flow returns a sign-in of one step that finds Found.
//
// Returns:
//   - signin.Flow: the sign-in.
//
//nolint:ireturn // A flow is handed out by its contract.
func (f *Subsonic) flow() signin.Flow {
	found := f.Found

	return signin.Once(func(context.Context) (signin.Result, error) { return found, nil })
}

// record keeps a form.
//
// Parameters:
//   - rawURL: the server address.
//   - user: the account name or the server's key.
//   - password: the password.
func (f *Subsonic) record(rawURL, user string, password secrets.Secret) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Forms = append(f.Forms, SubsonicForm{Password: password, URL: rawURL, User: user})
}
