// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
)

// Timing and names of the sign-ins.
const (
	// signInPoll is how often a sign-in checks for the user's approval.
	signInPoll = time.Second
	// jellyfinSourceName names Jellyfin servers: on the first run's button and in the add source
	// menu, and as the name of a server added.
	jellyfinSourceName = "Jellyfin"
	// plexSourceName names Plex servers: on the first run's button and in the add source menu,
	// and as the name of a server added.
	plexSourceName = "Plex"
)

// errPlexServerGone is returned when the server of a Plex source is no longer on the account
// the user signed in with.
var errPlexServerGone = errors.New("the Plex server is not on this account")

// The admin signs in to the servers the flows ask for.
var (
	_ jellyfindialog.Adder = (*accountAdmin)(nil)
	_ plexdialog.Linker    = (*accountAdmin)(nil)
)

// AddJellyfin waits for the user to approve the Quick Connect code, then adds the server as
// Jellyfin, or with the first number from two that no source has, and registers its playback
// source. A cancel stops the wait but not the add that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - qc: the sign-in.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the wait's failure or end, or the add's failure.
func (a *accountAdmin) AddJellyfin(ctx context.Context, qc *jellyfin.QuickConnect) (accounts.Connection, error) {
	login, err := qc.Wait(ctx, signInPoll)
	if err != nil {
		return accounts.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	return a.enlistJellyfin(ctx, &login)
}

// AddJellyfinPassword logs in to a Jellyfin server with a password and adds it. The password
// goes no further than the login.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the secrets store or login failure, or the add's failure.
func (a *accountAdmin) AddJellyfinPassword(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (accounts.Connection, error) {
	login, err := a.loginJellyfin(ctx, rawURL, user, password)
	if err != nil {
		return accounts.Connection{}, err
	}

	return a.enlistJellyfin(ctx, &login)
}

// RelinkJellyfin waits for the user to approve the Quick Connect code, then stores the new
// token for the server with key and builds its server again.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the server's key.
//   - qc: the sign-in.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: the wait's failure or end, or the relink's failure.
func (a *accountAdmin) RelinkJellyfin(
	ctx context.Context, key string, qc *jellyfin.QuickConnect,
) (accounts.Connection, error) {
	login, err := qc.Wait(ctx, signInPoll)
	if err != nil {
		return accounts.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	return a.relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return jellyfin.Relink(ctx, a.db, creds, acct, &login)
	})
}

// RelinkJellyfinPassword logs in to a Jellyfin server with a password and stores the new token
// for the server with key.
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
//   - error: the secrets store or login failure, or the relink's failure.
func (a *accountAdmin) RelinkJellyfinPassword(
	ctx context.Context, key, rawURL, user string, password secrets.Secret,
) (accounts.Connection, error) {
	login, err := a.loginJellyfin(ctx, rawURL, user, password)
	if err != nil {
		return accounts.Connection{}, err
	}

	return a.relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return jellyfin.Relink(ctx, a.db, creds, acct, &login)
	})
}

// StartJellyfin starts a Quick Connect sign-in to a Jellyfin server as a new device, once the
// secrets store is open, so the user approves nothing that cannot be kept.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//
// Returns:
//   - *jellyfin.QuickConnect: the sign-in, with its code.
//   - error: the secrets store failure, [jellyfin.ErrQuickConnectOff], or the call failure.
func (a *accountAdmin) StartJellyfin(ctx context.Context, rawURL string) (*jellyfin.QuickConnect, error) {
	_, err := a.creds.Open(ctx)
	if err != nil {
		return nil, err
	}

	deviceID, err := accounts.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}

	return jellyfin.StartQuickConnect(ctx, rawURL, deviceID, a.http) //nolint:wrapcheck // Named by the dialog.
}

// enlistJellyfin adds a Jellyfin server the user signed in to and registers its playback
// source.
//
// Parameters:
//   - ctx: bounds the writes.
//   - login: the login.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the secrets store or database failure.
func (a *accountAdmin) enlistJellyfin(ctx context.Context, login *jellyfin.Login) (accounts.Connection, error) {
	creds, err := a.creds.Open(ctx)
	if err != nil {
		return accounts.Connection{}, err
	}

	name, err := a.freeName(ctx, jellyfinSourceName)
	if err != nil {
		return accounts.Connection{}, err
	}

	added, err := jellyfin.Add(ctx, a.db, creds, name, login)
	if err != nil {
		return accounts.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	return a.connector.Enlist(ctx, creds, &added, a.registry, a.http), nil
}

// loginJellyfin logs in to a Jellyfin server with a password as a new device, once the secrets
// store is open.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - jellyfin.Login: the login.
//   - error: the secrets store failure, or the login failure.
func (a *accountAdmin) loginJellyfin(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (jellyfin.Login, error) {
	_, err := a.creds.Open(ctx)
	if err != nil {
		return jellyfin.Login{}, err
	}

	deviceID, err := accounts.NewDeviceID()
	if err != nil {
		return jellyfin.Login{}, err //nolint:wrapcheck // remote errors already say what failed.
	}

	login, err := jellyfin.LogIn(ctx, rawURL, deviceID, user, password, a.http)
	if err != nil {
		return jellyfin.Login{}, err //nolint:wrapcheck // The dialog names the server.
	}

	return login, nil
}

// relink stores new credentials for the server with key through store, then builds its server
// again and registers its playback source in place of the old one.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - store: stores the credentials for the account, and returns it as stored.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or the failure of store.
func (a *accountAdmin) relink(
	ctx context.Context, key string,
	store func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error),
) (accounts.Connection, error) {
	creds, err := a.creds.Open(ctx)
	if err != nil {
		return accounts.Connection{}, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return accounts.Connection{}, err
	}

	relinked, err := store(creds, &acct)
	if err != nil {
		return accounts.Connection{}, err
	}

	return a.connector.Enlist(ctx, creds, &relinked, a.registry, a.http), nil
}
