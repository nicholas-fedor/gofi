// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// Subsonic is a Subsonic server adder and editor that records what it is asked and answers from
// memory, as the Add Navidrome / Subsonic board's server answers. It keeps the passwords it is given so the
// tests can check where they went.
type Subsonic struct {
	// TestErr fails Test and TestSubsonicEdit when set.
	TestErr error
	// AddErr fails Add, SignInAgain and EditSubsonic when set.
	AddErr error
	// Forms records each form asked about, in order.
	Forms []SubsonicForm
	// Found is what Test, TestSubsonicEdit and Add return.
	Found signin.Result
	// Conn is what Add, SignInAgain and EditSubsonic return.
	Conn accounts.Connection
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
	var conn accounts.Connection

	return &Subsonic{
		TestErr: nil, AddErr: nil, Conn: conn,
		Found: signin.Result{
			Secrets: nil, Extra: nil, Name: "Navidrome", URL: "", User: "", Software: "navidrome",
			Summary: "Navidrome 0.58", Albums: boardAlbums,
		},
		Forms: nil, mu: sync.Mutex{},
	}
}

// Add records the form and returns Conn and Found, or AddErr.
//
// Parameters:
//   - in: the form.
//
// Returns:
//   - accounts.Connection: Conn.
//   - signin.Result: Found.
//   - error: AddErr.
func (f *Subsonic) Add(_ context.Context, _, _ string, in *signin.Inputs) (accounts.Connection, signin.Result, error) {
	f.record(in.Text[signin.FieldURL], in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword])

	return f.Conn, f.Found, f.AddErr
}

// EditSubsonic records the edit's form, with the key as its user, and returns Conn, or AddErr.
//
// Parameters:
//   - key: the server's key.
//   - edit: the address, the user and the password after the edit.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: AddErr.
func (f *Subsonic) EditSubsonic(_ context.Context, key, _ string, edit *subsonic.Edit) (accounts.Connection, error) {
	f.record(edit.URL, key, edit.Password)

	return f.Conn, f.AddErr
}

// SignInAgain records the form, with the key as its user, and returns Conn, or AddErr.
//
// Parameters:
//   - key: the server's key.
//   - in: the form.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: AddErr.
func (f *Subsonic) SignInAgain(_ context.Context, key, _ string, in *signin.Inputs) (accounts.Connection, error) {
	f.record(in.Text[signin.FieldURL], key, in.Secrets[signin.FieldPassword])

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

// TestSubsonicEdit records the edit's form, with the key as its user, and returns Found, or
// TestErr.
//
// Parameters:
//   - key: the server's key.
//   - edit: the address, the user and the password after the edit.
//
// Returns:
//   - signin.Result: Found.
//   - error: TestErr.
func (f *Subsonic) TestSubsonicEdit(_ context.Context, key string, edit *subsonic.Edit) (signin.Result, error) {
	f.record(edit.URL, key, edit.Password)

	return f.Found, f.TestErr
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
