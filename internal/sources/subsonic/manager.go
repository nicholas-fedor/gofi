// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// Manager adds, tests, signs in to again and edits the Subsonic servers of the running gofi,
// through the manager of its sources. A password becomes a salted token and goes no further.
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

// AddSubsonic logs in to a Subsonic server and adds it through [Add], named after the software
// it runs, then builds its server and registers its playback source as startup does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - accounts.Connection: the new server's connection, which carries why its server could not be
//     built when that failed after the add.
//   - Login: what the server reported.
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store, a login failure such as
//     [ErrBadCredentials], or the database or secrets failure. Nothing is stored then.
func (m *Manager) AddSubsonic(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (accounts.Connection, Login, error) {
	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return accounts.Connection{}, Login{}, err
	}

	auth, err := TokenAuth(user, password)
	if err != nil {
		return accounts.Connection{}, Login{}, fmt.Errorf("log in: %w", err)
	}

	login, err := LogIn(ctx, rawURL, auth, m.accounts.Client())
	if err != nil {
		return accounts.Connection{}, Login{}, err
	}

	name, err := m.accounts.FreeName(ctx, serverName(login.Software.Type, Name))
	if err != nil {
		return accounts.Connection{}, Login{}, err
	}

	added, login, err := Add(ctx, m.accounts.DB(), creds, name, rawURL, auth, m.accounts.Client())
	if err != nil {
		return accounts.Connection{}, Login{}, err
	}

	return m.accounts.Enlist(ctx, creds, &added), login, nil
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

// RelinkSubsonic logs in to the Subsonic server with key again with a salted token made from the
// password, and stores the new credentials for it, keeping its ID and name.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: the secrets store failure, a login failure, or the relink's failure.
func (m *Manager) RelinkSubsonic(
	ctx context.Context, key, rawURL, user string, password secrets.Secret,
) (accounts.Connection, error) {
	auth, err := TokenAuth(user, password)
	if err != nil {
		return accounts.Connection{}, fmt.Errorf("log in: %w", err)
	}

	return m.accounts.Relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return Relink(ctx, m.accounts.DB(), creds, acct, rawURL, auth, m.accounts.Client())
	})
}

// TestSubsonic logs in to a Subsonic server with a salted token made from the password and
// reports what it says. Nothing reaches the secrets store or the database.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - Login: what the server reported.
//   - error: a login failure such as [ErrBadCredentials], or the call failure.
func (m *Manager) TestSubsonic(ctx context.Context, rawURL, user string, password secrets.Secret) (Login, error) {
	auth, err := TokenAuth(user, password)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	return LogIn(ctx, rawURL, auth, m.accounts.Client())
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
func (m *Manager) TestSubsonicEdit(ctx context.Context, key string, edit *Edit) (Login, error) {
	if !edit.Password.Empty() {
		return m.TestSubsonic(ctx, edit.URL, edit.User, edit.Password)
	}

	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return Login{}, err
	}

	acct, err := m.accounts.ByKey(ctx, key)
	if err != nil {
		return Login{}, err
	}

	fields, err := accounts.Credentials(ctx, creds, &acct)
	if err != nil {
		return Login{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	auth, err := AuthFromFields(edit.User, fields)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	return LogIn(ctx, edit.URL, auth, m.accounts.Client())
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
