// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// Subsonic is a Subsonic server adder and editor that records what it is asked and answers from
// memory, as the Add Navidrome / Subsonic board's server answers. It keeps the passwords it is given so the
// tests can check where they went.
type Subsonic struct {
	// TestErr fails TestSubsonic when set.
	TestErr error
	// AddErr fails AddSubsonic, RelinkSubsonic and EditSubsonic when set.
	AddErr error
	// Forms records each form asked about, in order.
	Forms []SubsonicForm
	// Login is what TestSubsonic, TestSubsonicEdit and AddSubsonic return.
	Login subsonic.Login
	// Conn is what AddSubsonic, RelinkSubsonic and EditSubsonic return.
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
		Login: subsonic.Login{
			Software: subsonic.Software{Type: "navidrome", Version: "0.58", API: "1.16.1", OpenSubsonic: true},
			Albums:   boardAlbums,
		},
		Forms: nil, mu: sync.Mutex{},
	}
}

// AddSubsonic records the form and returns Conn and Login, or AddErr.
//
// Parameters:
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: Conn.
//   - subsonic.Login: Login.
//   - error: AddErr.
func (f *Subsonic) AddSubsonic(
	_ context.Context, rawURL, user string, password secrets.Secret,
) (accounts.Connection, subsonic.Login, error) {
	f.record(rawURL, user, password)

	return f.Conn, f.Login, f.AddErr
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

// RelinkSubsonic records the form, with the key as its user, and returns Conn, or AddErr.
//
// Parameters:
//   - key: the server's key.
//   - rawURL: the server address.
//   - password: the password.
//
// Returns:
//   - accounts.Connection: Conn.
//   - error: AddErr.
func (f *Subsonic) RelinkSubsonic(
	_ context.Context, key, rawURL, _ string, password secrets.Secret,
) (accounts.Connection, error) {
	f.record(rawURL, key, password)

	return f.Conn, f.AddErr
}

// TestSubsonic records the form and returns Login, or TestErr.
//
// Parameters:
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the password.
//
// Returns:
//   - subsonic.Login: Login.
//   - error: TestErr.
func (f *Subsonic) TestSubsonic(
	_ context.Context, rawURL, user string, password secrets.Secret,
) (subsonic.Login, error) {
	f.record(rawURL, user, password)

	return f.Login, f.TestErr
}

// TestSubsonicEdit records the edit's form, with the key as its user, and returns Login, or
// TestErr.
//
// Parameters:
//   - key: the server's key.
//   - edit: the address, the user and the password after the edit.
//
// Returns:
//   - subsonic.Login: Login.
//   - error: TestErr.
func (f *Subsonic) TestSubsonicEdit(_ context.Context, key string, edit *subsonic.Edit) (subsonic.Login, error) {
	f.record(edit.URL, key, edit.Password)

	return f.Login, f.TestErr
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
