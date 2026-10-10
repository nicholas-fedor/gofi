// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// ServerAdder logs in to the servers the add flows ask for, and adds them. Its calls run
// outside the update loop. Credentials go only to the secrets store, through the same code the
// source commands use, and a password outlives no call.
type ServerAdder interface {
	// TestSubsonic logs in to a Subsonic server at rawURL as user and reports what it says,
	// storing nothing.
	TestSubsonic(ctx context.Context, rawURL, user string, password secrets.Secret) (remote.SubsonicLogin, error)
	// AddSubsonic logs in to a Subsonic server at rawURL as user, adds it under a name no
	// source has, and registers its playback source.
	AddSubsonic(
		ctx context.Context, rawURL, user string, password secrets.Secret,
	) (remote.Connection, remote.SubsonicLogin, error)
	// RelinkSubsonic logs in to the Subsonic server with key again and stores the new
	// credentials for it.
	RelinkSubsonic(ctx context.Context, key, rawURL, user string, password secrets.Secret) (remote.Connection, error)
}

// secretsHolder holds the secrets store of the running gofi: the one opened at startup, or the
// one opened when a flow first needs it. It is safe for concurrent use.
type secretsHolder struct {
	// store is the open store, or nil.
	store secrets.Store
	// open opens the store, or is nil when it cannot be opened while the TUI runs.
	open func(ctx context.Context) (secrets.Store, error)
	// mu guards store.
	mu sync.Mutex
}

// Server names the add flows give, from the source name rules.
const (
	// subsonicName names a Subsonic server that does not name its software.
	subsonicName = "Subsonic"
	// nameSuffixStart is the number the second source of a name ends in.
	nameSuffixStart = 2
)

// The admin adds the servers the flows ask for.
var _ ServerAdder = (*accountAdmin)(nil)

// newSecretsHolder returns a holder of store, or of the store open opens when one is needed.
//
// Parameters:
//   - store: the store opened at startup, or nil.
//   - open: opens the store, or nil.
//
// Returns:
//   - *secretsHolder: the holder.
func newSecretsHolder(store secrets.Store, open func(ctx context.Context) (secrets.Store, error)) *secretsHolder {
	return &secretsHolder{store: store, open: open, mu: sync.Mutex{}}
}

// AddSubsonic logs in to a Subsonic server and adds it through [remote.AddSubsonic], named
// after the software it runs, then builds its server and registers its playback source as
// startup does. The password becomes a salted token here and goes no further.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - remote.Connection: the new server's connection, which carries why its server could not be
//     built when that failed after the add.
//   - remote.SubsonicLogin: what the server reported.
//   - error: errNoSecrets or the failure to open the secrets store, a login failure such as
//     [subsonic.ErrBadCredentials], or the database or secrets failure. Nothing is stored then.
func (a *accountAdmin) AddSubsonic(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (remote.Connection, remote.SubsonicLogin, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return remote.Connection{}, remote.SubsonicLogin{}, err
	}

	auth, err := subsonic.TokenAuth(user, password)
	if err != nil {
		return remote.Connection{}, remote.SubsonicLogin{}, fmt.Errorf("log in: %w", err)
	}

	login, err := remote.LoginSubsonic(ctx, rawURL, auth, a.http)
	if err != nil {
		return remote.Connection{}, remote.SubsonicLogin{}, err //nolint:wrapcheck // The dialog names the server.
	}

	name, err := a.freeName(ctx, serverName(login.Server.Type, subsonicName))
	if err != nil {
		return remote.Connection{}, remote.SubsonicLogin{}, err
	}

	added, login, err := remote.AddSubsonic(ctx, a.db, creds, name, rawURL, auth, a.http)
	if err != nil {
		return remote.Connection{}, remote.SubsonicLogin{}, err //nolint:wrapcheck // The dialog names the server.
	}

	return remote.Enlist(ctx, creds, &added, a.registry, a.http), login, nil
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
//   - remote.Connection: the server's new connection.
//   - error: the secrets store failure, a login failure, or the relink's failure.
func (a *accountAdmin) RelinkSubsonic(
	ctx context.Context, key, rawURL, user string, password secrets.Secret,
) (remote.Connection, error) {
	auth, err := subsonic.TokenAuth(user, password)
	if err != nil {
		return remote.Connection{}, fmt.Errorf("log in: %w", err)
	}

	return a.relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return remote.RelinkSubsonic(ctx, a.db, creds, acct, rawURL, auth, a.http)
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
//   - remote.SubsonicLogin: what the server reported.
//   - error: a login failure such as [subsonic.ErrBadCredentials], or the call failure.
func (a *accountAdmin) TestSubsonic(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (remote.SubsonicLogin, error) {
	auth, err := subsonic.TokenAuth(user, password)
	if err != nil {
		return remote.SubsonicLogin{}, fmt.Errorf("log in: %w", err)
	}

	return remote.LoginSubsonic(ctx, rawURL, auth, a.http) //nolint:wrapcheck // The dialog names the server.
}

// freeName returns base, or base with the first number from two on that no source has, so a
// second server of the same software gets a name of its own.
//
// Parameters:
//   - ctx: bounds the query.
//   - base: the name to start from.
//
// Returns:
//   - string: a name no source has, ignoring case.
//   - error: the query failure.
func (a *accountAdmin) freeName(ctx context.Context, base string) (string, error) {
	all, err := accounts.List(ctx, a.db)
	if err != nil {
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
	}

	taken := make(map[string]bool, len(all))
	for i := range all {
		taken[strings.ToLower(all[i].Name)] = true
	}

	name := base
	for n := nameSuffixStart; taken[strings.ToLower(name)]; n++ {
		name = base + "-" + strconv.Itoa(n)
	}

	return name, nil
}

// get returns the secrets store, opening it the first time when startup did not. A store that
// fails to open is asked again next time, as a keyring unlocked since may then answer.
//
// Parameters:
//   - ctx: bounds opening the store.
//
// Returns:
//   - secrets.Store: the store.
//   - error: errNoSecrets when the store cannot be opened while the TUI runs, or the failure
//     to open it.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (h *secretsHolder) get(ctx context.Context) (secrets.Store, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.store != nil {
		return h.store, nil
	}

	if h.open == nil {
		return nil, errNoSecrets
	}

	store, err := h.open(ctx)
	if err != nil {
		return nil, err
	}

	h.store = store

	return store, nil
}

// keep holds store from now on, in place of the store open opens.
//
// Parameters:
//   - store: the store.
func (h *secretsHolder) keep(store secrets.Store) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.store = store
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
