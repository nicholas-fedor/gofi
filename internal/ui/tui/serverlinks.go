// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// JellyfinAdder signs in to the Jellyfin servers the flows ask for, adds them, and signs in to
// them again. Its calls run outside the update loop. The token goes only to the secrets store.
type JellyfinAdder interface {
	// StartJellyfin starts a Quick Connect sign-in to the server at rawURL.
	StartJellyfin(ctx context.Context, rawURL string) (*remote.JellyfinQuickConnect, error)
	// AddJellyfin waits for the user to approve the Quick Connect code, then adds the server.
	AddJellyfin(ctx context.Context, qc *remote.JellyfinQuickConnect) (remote.Connection, error)
	// RelinkJellyfin waits for the user to approve the Quick Connect code, then stores the new
	// token for the server with key.
	RelinkJellyfin(ctx context.Context, key string, qc *remote.JellyfinQuickConnect) (remote.Connection, error)
	// AddJellyfinPassword logs in with a password and adds the server.
	AddJellyfinPassword(ctx context.Context, rawURL, user string, password secrets.Secret) (remote.Connection, error)
	// RelinkJellyfinPassword logs in with a password and stores the new token for the server
	// with key.
	RelinkJellyfinPassword(
		ctx context.Context, key, rawURL, user string, password secrets.Secret,
	) (remote.Connection, error)
}

// PlexLinker links the Plex servers the flows ask for through plex.tv, and links them again.
// Its calls run outside the update loop. The tokens go only to the secrets store.
type PlexLinker interface {
	// StartPlex starts a plex.tv sign-in with a code to enter at plex.tv/link.
	StartPlex(ctx context.Context) (*remote.PlexLink, error)
	// WaitPlex waits for the user to approve the code, then lists the servers to offer.
	WaitPlex(ctx context.Context, link *remote.PlexLink) ([]plex.Resource, error)
	// AddPlex adds a server of the approved account.
	AddPlex(ctx context.Context, link *remote.PlexLink, server *plex.Resource) (remote.Connection, error)
	// RelinkPlex stores the approved account's new tokens for the server with key.
	RelinkPlex(ctx context.Context, key string, link *remote.PlexLink) (remote.Connection, error)
}

// Timing and names of the sign-ins.
const (
	// signInPoll is how often a sign-in checks for the user's approval.
	signInPoll = time.Second
	// finishTimeout bounds the add that follows an approval, which a cancel no longer stops.
	finishTimeout = 2 * time.Minute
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
	_ JellyfinAdder = (*accountAdmin)(nil)
	_ PlexLinker    = (*accountAdmin)(nil)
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
//   - remote.Connection: the new server's connection.
//   - error: the wait's failure or end, or the add's failure.
func (a *accountAdmin) AddJellyfin(ctx context.Context, qc *remote.JellyfinQuickConnect) (remote.Connection, error) {
	login, err := qc.Wait(ctx, signInPoll)
	if err != nil {
		return remote.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	ctx, cancel := finishing(ctx)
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
//   - remote.Connection: the new server's connection.
//   - error: the secrets store or login failure, or the add's failure.
func (a *accountAdmin) AddJellyfinPassword(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (remote.Connection, error) {
	login, err := a.loginJellyfin(ctx, rawURL, user, password)
	if err != nil {
		return remote.Connection{}, err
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
//   - remote.Connection: the server's new connection.
//   - error: the wait's failure or end, or the relink's failure.
func (a *accountAdmin) RelinkJellyfin(
	ctx context.Context, key string, qc *remote.JellyfinQuickConnect,
) (remote.Connection, error) {
	login, err := qc.Wait(ctx, signInPoll)
	if err != nil {
		return remote.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	ctx, cancel := finishing(ctx)
	defer cancel()

	return a.relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return remote.RelinkJellyfin(ctx, a.db, creds, acct, &login)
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
//   - remote.Connection: the server's new connection.
//   - error: the secrets store or login failure, or the relink's failure.
func (a *accountAdmin) RelinkJellyfinPassword(
	ctx context.Context, key, rawURL, user string, password secrets.Secret,
) (remote.Connection, error) {
	login, err := a.loginJellyfin(ctx, rawURL, user, password)
	if err != nil {
		return remote.Connection{}, err
	}

	return a.relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return remote.RelinkJellyfin(ctx, a.db, creds, acct, &login)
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
//   - *remote.JellyfinQuickConnect: the sign-in, with its code.
//   - error: the secrets store failure, [jellyfin.ErrQuickConnectOff], or the call failure.
func (a *accountAdmin) StartJellyfin(ctx context.Context, rawURL string) (*remote.JellyfinQuickConnect, error) {
	_, err := a.creds.get(ctx)
	if err != nil {
		return nil, err
	}

	deviceID, err := remote.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}

	return remote.StartJellyfinQuickConnect(ctx, rawURL, deviceID, a.http) //nolint:wrapcheck // Named by the dialog.
}

// enlistJellyfin adds a Jellyfin server the user signed in to and registers its playback
// source.
//
// Parameters:
//   - ctx: bounds the writes.
//   - login: the login.
//
// Returns:
//   - remote.Connection: the new server's connection.
//   - error: the secrets store or database failure.
func (a *accountAdmin) enlistJellyfin(ctx context.Context, login *remote.JellyfinLogin) (remote.Connection, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return remote.Connection{}, err
	}

	name, err := a.freeName(ctx, jellyfinSourceName)
	if err != nil {
		return remote.Connection{}, err
	}

	added, err := remote.AddJellyfin(ctx, a.db, creds, name, login)
	if err != nil {
		return remote.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	return remote.Enlist(ctx, creds, &added, a.registry, a.http), nil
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
//   - remote.JellyfinLogin: the login.
//   - error: the secrets store failure, or the login failure.
func (a *accountAdmin) loginJellyfin(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (remote.JellyfinLogin, error) {
	_, err := a.creds.get(ctx)
	if err != nil {
		return remote.JellyfinLogin{}, err
	}

	deviceID, err := remote.NewDeviceID()
	if err != nil {
		return remote.JellyfinLogin{}, err //nolint:wrapcheck // remote errors already say what failed.
	}

	login, err := remote.LoginJellyfin(ctx, rawURL, deviceID, user, password, a.http)
	if err != nil {
		return remote.JellyfinLogin{}, err //nolint:wrapcheck // The dialog names the server.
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
//   - remote.Connection: the server's new connection.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or the failure of store.
func (a *accountAdmin) relink(
	ctx context.Context, key string,
	store func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error),
) (remote.Connection, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return remote.Connection{}, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return remote.Connection{}, err
	}

	relinked, err := store(creds, &acct)
	if err != nil {
		return remote.Connection{}, err
	}

	return remote.Enlist(ctx, creds, &relinked, a.registry, a.http), nil
}

// finishing returns the context of the work that follows an approval: ctx without its
// cancellation, so a cancel that lands once the user approved leaves no half-made source, bounded
// by finishTimeout.
//
// Parameters:
//   - ctx: the wait's context.
//
// Returns:
//   - [context.Context]: the context.
//   - [context.CancelFunc]: releases it.
func finishing(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
}
