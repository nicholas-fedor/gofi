// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// SourceEditor edits the servers the Sources view's edit dialogs ask for: their names, addresses,
// users and sign-ins. Its calls run outside the update loop. Each edit keeps the server's key, so
// its songs in the queue and its playlist entries stay its own, and builds and registers its
// server again. A new password outlives no call.
type SourceEditor interface {
	// EditSubsonic gives the Subsonic server with key its new name, address, user and password.
	EditSubsonic(ctx context.Context, key, name string, edit *remote.SubsonicEdit) (remote.Connection, error)
	// TestSubsonicEdit logs in to the Subsonic server with key as the edit would, storing nothing.
	TestSubsonicEdit(ctx context.Context, key string, edit *remote.SubsonicEdit) (remote.SubsonicLogin, error)
	// EditJellyfin gives the Jellyfin server with key its new name and address, keeping its token.
	EditJellyfin(ctx context.Context, key, name, rawURL string) (remote.Connection, error)
	// EditJellyfinPassword signs in to the Jellyfin server with key with a password, then gives it
	// its new name and the new token.
	EditJellyfinPassword(
		ctx context.Context, key, name, rawURL, user string, password secrets.Secret,
	) (remote.Connection, error)
	// StartJellyfinEdit starts a Quick Connect sign-in to the Jellyfin server with key at rawURL.
	StartJellyfinEdit(ctx context.Context, key, rawURL string) (*remote.JellyfinQuickConnect, error)
	// EditJellyfinQuick waits for the user to approve the Quick Connect code, then gives the
	// Jellyfin server with key its new name and the new token.
	EditJellyfinQuick(ctx context.Context, key, name string, qc *remote.JellyfinQuickConnect) (remote.Connection, error)
	// RenameSource gives the server with key a new name, as the Plex edit does.
	RenameSource(ctx context.Context, key, name string) (remote.Connection, error)
}

// accountUpdate records the kind's part of an edit for an account, and returns it as stored.
type accountUpdate func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error)

// The admin edits the servers the dialogs ask for.
var _ SourceEditor = (*accountAdmin)(nil)

// EditJellyfin records a new name and address for a Jellyfin server, once its stored token works
// at the address, as [remote.UpdateJellyfin] checks it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - rawURL: the new address, or the current one.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, the update's failure, or the rename's.
func (a *accountAdmin) EditJellyfin(ctx context.Context, key, name, rawURL string) (remote.Connection, error) {
	return a.editServer(ctx, key, name, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		edit := remote.JellyfinEdit{Login: nil, URL: rawURL}

		return remote.UpdateJellyfin(ctx, a.db, creds, acct, &edit, a.http)
	})
}

// EditJellyfinPassword logs in to a Jellyfin server with a password as the device its tokens are
// tied to, then records the new name and the new token. The password goes no further than the
// login.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, the login failure, or the update's failure.
func (a *accountAdmin) EditJellyfinPassword(
	ctx context.Context, key, name, rawURL, user string, password secrets.Secret,
) (remote.Connection, error) {
	return a.editServer(ctx, key, name, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		device, err := remote.JellyfinDevice(acct)
		if err != nil {
			return accounts.Account{}, err //nolint:wrapcheck // remote errors already say what failed.
		}

		login, err := remote.LoginJellyfin(ctx, rawURL, device, user, password, a.http)
		if err != nil {
			return accounts.Account{}, err //nolint:wrapcheck // The dialog names the server.
		}

		return remote.UpdateJellyfin(ctx, a.db, creds, acct, &remote.JellyfinEdit{Login: &login, URL: ""}, a.http)
	})
}

// EditJellyfinQuick waits for the user to approve the Quick Connect code, then records the new
// name and the new token. A cancel stops the wait but not the edit that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - qc: the sign-in.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: the wait's failure or end, a name [accounts.CheckRename] refuses, or the update's
//     failure.
func (a *accountAdmin) EditJellyfinQuick(
	ctx context.Context, key, name string, qc *remote.JellyfinQuickConnect,
) (remote.Connection, error) {
	login, err := qc.Wait(ctx, signInPoll)
	if err != nil {
		return remote.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	ctx, cancel := finishing(ctx)
	defer cancel()

	return a.editServer(ctx, key, name, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return remote.UpdateJellyfin(ctx, a.db, creds, acct, &remote.JellyfinEdit{Login: &login, URL: ""}, a.http)
	})
}

// EditSubsonic records a new name, address, user and password for a Subsonic server through
// [remote.UpdateSubsonic], which logs in before it stores anything. An empty password keeps the
// stored credentials.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - edit: the address, the user and the password after the edit.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, or the update's failure, such as
//     [subsonic.ErrBadCredentials].
func (a *accountAdmin) EditSubsonic(
	ctx context.Context, key, name string, edit *remote.SubsonicEdit,
) (remote.Connection, error) {
	return a.editServer(ctx, key, name, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return remote.UpdateSubsonic(ctx, a.db, creds, acct, edit, a.http)
	})
}

// RenameSource gives a server a new name and builds its server again.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, or the rename's failure.
func (a *accountAdmin) RenameSource(ctx context.Context, key, name string) (remote.Connection, error) {
	return a.editServer(ctx, key, name, func(_ secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return *acct, nil
	})
}

// StartJellyfinEdit starts a Quick Connect sign-in to a Jellyfin server as the device its tokens
// are tied to, once the secrets store is open.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - rawURL: the server address.
//
// Returns:
//   - *remote.JellyfinQuickConnect: the sign-in, with its code.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or the start's failure.
func (a *accountAdmin) StartJellyfinEdit(
	ctx context.Context, key, rawURL string,
) (*remote.JellyfinQuickConnect, error) {
	_, err := a.creds.get(ctx)
	if err != nil {
		return nil, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return nil, err
	}

	device, err := remote.JellyfinDevice(&acct)
	if err != nil {
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}

	return remote.StartJellyfinQuickConnect(ctx, rawURL, device, a.http) //nolint:wrapcheck // Named by the dialog.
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
//   - remote.SubsonicLogin: what the server reported.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or a login failure such as
//     [subsonic.ErrBadCredentials].
func (a *accountAdmin) TestSubsonicEdit(
	ctx context.Context, key string, edit *remote.SubsonicEdit,
) (remote.SubsonicLogin, error) {
	if !edit.Password.Empty() {
		return a.TestSubsonic(ctx, edit.URL, edit.User, edit.Password)
	}

	creds, err := a.creds.get(ctx)
	if err != nil {
		return remote.SubsonicLogin{}, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return remote.SubsonicLogin{}, err
	}

	fields, err := accounts.Credentials(ctx, creds, &acct)
	if err != nil {
		return remote.SubsonicLogin{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	auth, err := subsonic.AuthFromFields(edit.User, fields)
	if err != nil {
		return remote.SubsonicLogin{}, fmt.Errorf("log in: %w", err)
	}

	return remote.LoginSubsonic(ctx, edit.URL, auth, a.http) //nolint:wrapcheck // The dialog names the server.
}

// editAccount checks a new name before anything changes, records the kind's part of an edit, and
// renames the account when the name changed, as gofi source edit does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - creds: the secrets store, or nil for a source that keeps no credentials.
//   - update: records the kind's part of the edit.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [accounts.ErrNoAccount], a name [accounts.CheckRename] refuses, or the failure of
//     update or of the rename.
func (a *accountAdmin) editAccount(
	ctx context.Context, key, name string, creds secrets.Store, update accountUpdate,
) (accounts.Account, error) {
	acct, err := a.find(ctx, key)
	if err != nil {
		return accounts.Account{}, err
	}

	renamed := name != acct.Name
	if renamed {
		err = accounts.CheckRename(ctx, a.db, &acct, name)
		if err != nil {
			return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
		}
	}

	edited, err := update(creds, &acct)
	if err != nil {
		return accounts.Account{}, err
	}

	if !renamed {
		return edited, nil
	}

	return accounts.Rename(ctx, a.db, &edited, name) //nolint:wrapcheck // accounts errors already say what failed.
}

// editServer edits a server: it checks the new name before anything changes, records the kind's
// part, renames the server when the name changed, then builds its server again and registers its
// playback source in place of the old one.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - update: records the kind's part of the edit.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: the secrets store failure, [accounts.ErrNoAccount], a name [accounts.CheckRename]
//     refuses, or the failure of update or of the rename.
func (a *accountAdmin) editServer(
	ctx context.Context, key, name string, update accountUpdate,
) (remote.Connection, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return remote.Connection{}, err
	}

	edited, err := a.editAccount(ctx, key, name, creds, update)
	if err != nil {
		return remote.Connection{}, err
	}

	return remote.Enlist(ctx, creds, &edited, a.registry, a.http), nil
}
