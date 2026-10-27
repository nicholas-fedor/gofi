// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// Manager edits the Subsonic servers of the running gofi, through the manager of its sources. A
// password becomes a salted token and goes no further.
type Manager struct {
	// accounts finds, names, stores and registers the servers.
	accounts *accounts.Manager
}

// Name names a Subsonic server that does not name its software.
const Name = "Subsonic"

// NewManager returns the manager of the Subsonic servers.
//
// Parameters:
//   - accts: the manager of the running gofi's sources.
//
// Returns:
//   - *Manager: the manager.
func NewManager(accts *accounts.Manager) *Manager {
	return &Manager{accounts: accts}
}

// EditSubsonic records a new name, address, user and password for a Subsonic server through
// [Update], which logs in before it stores anything, then builds its server again. An empty
// password keeps the stored credentials.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - edit: the address, the user and the password after the edit.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, or the update's failure, such as
//     [ErrBadCredentials].
func (m *Manager) EditSubsonic(ctx context.Context, key, name string, edit *Edit) (accounts.Connection, error) {
	return m.accounts.EditServer(ctx, key, name,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			return Update(ctx, m.accounts.DB(), creds, acct, edit, m.accounts.Client())
		})
}

// TestSubsonicEdit logs in to a Subsonic server at the edit's address as its user: with a salted
// token made from a new password, or with the stored credentials when the password is empty.
// Nothing reaches the secrets store or the database.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - edit: the address, the user and the password after the edit.
//
// Returns:
//   - Login: what the server reported.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or a login failure such as
//     [ErrBadCredentials].
func (m *Manager) TestSubsonicEdit(ctx context.Context, key string, edit *Edit) (signin.Result, error) {
	auth, err := m.editAuth(ctx, key, edit)
	if err != nil {
		return signin.Result{}, err
	}

	login, err := LogIn(ctx, edit.URL, auth, m.accounts.Client())
	if err != nil {
		return signin.Result{}, err
	}

	return result(edit.URL, &auth, &login), nil
}

// editAuth returns the credentials an edit logs in with: a salted token made from its new
// password, or the stored credentials when the password is empty.
//
// Parameters:
//   - ctx: bounds the reads.
//   - key: the server's key.
//   - edit: the edit.
//
// Returns:
//   - Auth: the credentials.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or credentials that are missing.
func (m *Manager) editAuth(ctx context.Context, key string, edit *Edit) (Auth, error) {
	if !edit.Password.Empty() {
		auth, err := TokenAuth(edit.User, edit.Password)
		if err != nil {
			return Auth{}, fmt.Errorf("log in: %w", err)
		}

		return auth, nil
	}

	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return Auth{}, err
	}

	acct, err := m.accounts.ByKey(ctx, key)
	if err != nil {
		return Auth{}, err
	}

	return storedAuth(ctx, creds, &acct, edit.User)
}

// serverName returns the source name for a server that names its software: the software's name
// with its first letter in capitals, such as Navidrome, kept to the letters, digits, dots,
// dashes and underscores a source name allows, or fallback when nothing of it is left.
//
// Parameters:
//   - software: the software the server names, such as navidrome, or "".
//   - fallback: the name when the software gives none, such as Subsonic.
//
// Returns:
//   - string: the name, which [accounts.CheckName] accepts.
func serverName(software, fallback string) string {
	kept := strings.Map(func(char rune) rune {
		switch {
		case char < unicode.MaxASCII && (unicode.IsLetter(char) || unicode.IsDigit(char)):
			return char
		case char == '.', char == '-', char == '_':
			return char
		case unicode.IsSpace(char):
			return '-'
		default:
			return -1
		}
	}, strings.TrimSpace(software))

	kept = strings.TrimLeft(kept, ".-_")
	if kept == "" || accounts.CheckName(kept) != nil {
		return fallback
	}

	return strings.ToUpper(kept[:1]) + kept[1:]
}
