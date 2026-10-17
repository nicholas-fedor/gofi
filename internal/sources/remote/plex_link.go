// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// PlexLink is a plex.tv sign-in: the PIN waiting for the user to approve it, then the account
// token it brings, which only the link holds until a server is added or the link is dropped.
// It is safe for concurrent use.
type PlexLink struct {
	// tv talks to plex.tv as the client the sign-in belongs to.
	tv *plex.TV
	// http sends the requests to the account's servers.
	http *http.Client
	// expires is when the PIN stops being valid, or zero when plex.tv did not say.
	expires time.Time
	// account is the account token once the user approved the PIN, or empty before.
	account secrets.Secret
	// base is plex.tv's address.
	base string
	// clientID names gofi among the account's devices.
	clientID string
	// pin is the PIN.
	pin plex.PIN
	// mu guards account.
	mu sync.Mutex
}

// Plex sign-in failures.
var (
	// ErrLinkExpired is returned by [PlexLink.Wait] when the PIN expired before the user
	// approved it.
	ErrLinkExpired = errors.New("the Plex code expired")
	// ErrNotLinked is returned when a link is asked for what only an approved one has.
	ErrNotLinked = errors.New("the Plex sign-in was not approved")
)

// StartPlexLink starts a plex.tv sign-in with a short code the user enters at [plex.LinkPage].
//
// Parameters:
//   - ctx: bounds the call.
//   - client: the HTTP client.
//   - base: plex.tv's address, usually [plex.TVBase].
//   - clientID: the client identifier, which names gofi among the account's devices.
//
// Returns:
//   - *PlexLink: the sign-in.
//   - error: the call failure.
func StartPlexLink(ctx context.Context, client *http.Client, base, clientID string) (*PlexLink, error) {
	link, err := newPlexLink(client, base, clientID)
	if err != nil {
		return nil, err
	}

	pin, err := link.tv.CreateLinkPIN(ctx)
	if err != nil {
		return nil, fmt.Errorf("start Plex sign-in: %w", err)
	}

	link.setPIN(pin)

	return link, nil
}

// StartPlexAuth starts a plex.tv sign-in with a long code the user approves through
// [PlexLink.AuthURL].
//
// Parameters:
//   - ctx: bounds the call.
//   - client: the HTTP client.
//   - base: plex.tv's address, usually [plex.TVBase].
//   - clientID: the client identifier, which names gofi among the account's devices.
//
// Returns:
//   - *PlexLink: the sign-in.
//   - error: the call failure.
func StartPlexAuth(ctx context.Context, client *http.Client, base, clientID string) (*PlexLink, error) {
	link, err := newPlexLink(client, base, clientID)
	if err != nil {
		return nil, err
	}

	pin, err := link.tv.CreatePIN(ctx)
	if err != nil {
		return nil, fmt.Errorf("start Plex sign-in: %w", err)
	}

	link.setPIN(pin)

	return link, nil
}

// Add reaches a server of the approved account and adds it as a source. Only the server's and
// the account's tokens reach the secrets store, and the link drops the account token after.
//
// Parameters:
//   - ctx: bounds the calls and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the source name.
//   - server: the server, from [PlexLink.Servers].
//
// Returns:
//   - accounts.Account: the added account.
//   - error: [ErrNotLinked], [plex.ErrUnreachable], or the database or secrets failure.
func (l *PlexLink) Add(
	ctx context.Context, db *store.Store, creds secrets.Store, name string, server *plex.Resource,
) (accounts.Account, error) {
	acct, fields, err := l.reach(ctx, server)
	if err != nil {
		return accounts.Account{}, err
	}

	acct.Name, acct.InSearch = name, true

	added, err := accounts.Add(ctx, db, creds, &acct, fields)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	l.Forget()

	return added, nil
}

// AuthURL returns the page where the user approves the long code of [StartPlexAuth].
//
// Returns:
//   - string: the link to open in a browser.
func (l *PlexLink) AuthURL() string {
	return l.tv.AuthURL(l.pin)
}

// Code returns the code the user enters at [plex.LinkPage].
//
// Returns:
//   - string: the code, such as K7Q4.
func (l *PlexLink) Code() string {
	return l.pin.Code
}

// ExpiresIn returns how long the PIN stays valid after plex.tv made it.
//
// Returns:
//   - [time.Duration]: the time, or zero when plex.tv did not say.
func (l *PlexLink) ExpiresIn() time.Duration {
	return time.Duration(l.pin.ExpiresIn) * time.Second
}

// Forget drops the account token.
func (l *PlexLink) Forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.account = secrets.Secret{}
}

// Relink reaches a server of the approved account and stores its tokens for a Plex source the
// user signed in to again, keeping its ID and name. The link drops the account token after.
//
// Parameters:
//   - ctx: bounds the calls and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - server: the server, from [PlexLink.Servers].
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrNotLinked], [plex.ErrUnreachable], or the database or secrets failure.
func (l *PlexLink) Relink(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, server *plex.Resource,
) (accounts.Account, error) {
	again, fields, err := l.reach(ctx, server)
	if err != nil {
		return accounts.Account{}, err
	}

	again.ID, again.Name, again.Added, again.InSearch = acct.ID, acct.Name, acct.Added, acct.InSearch

	relinked, err := accounts.Relink(ctx, db, creds, &again, fields)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	l.Forget()

	return relinked, nil
}

// Servers lists the Plex Media Servers the approved account can reach.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []plex.Resource: the servers.
//   - error: [ErrNotLinked], or the call failure.
func (l *PlexLink) Servers(ctx context.Context) ([]plex.Resource, error) {
	account, err := l.token()
	if err != nil {
		return nil, err
	}

	servers, err := l.tv.Servers(ctx, account)
	if err != nil {
		return nil, fmt.Errorf("list Plex servers: %w", err)
	}

	return servers, nil
}

// Wait checks every poll whether the user approved the PIN, and keeps the account token once
// they did.
//
// Parameters:
//   - ctx: bounds the wait, which stops when it ends.
//   - poll: how long to wait between checks.
//
// Returns:
//   - error: [ErrLinkExpired], the cancellation of ctx, or the call failure.
func (l *PlexLink) Wait(ctx context.Context, poll time.Duration) error {
	if !l.expires.IsZero() {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, l.expires)
		defer cancel()
	}

	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	for {
		account, err := l.tv.Claim(ctx, l.pin)

		switch {
		case err == nil:
			l.mu.Lock()

			l.account = account
			l.mu.Unlock()

			return nil
		case ctx.Err() != nil:
			return l.waitEnded(ctx)
		case !errors.Is(err, plex.ErrPending):
			return fmt.Errorf("finish Plex sign-in: %w", err)
		default:
			// The user has not approved the PIN yet.
		}

		select {
		case <-ctx.Done():
			return l.waitEnded(ctx)
		case <-ticker.C:
		}
	}
}

// reach finds the best address of a server of the approved account and returns the account to
// keep for it, without its name, and its credential fields.
//
// Parameters:
//   - ctx: bounds the checks.
//   - server: the server.
//
// Returns:
//   - accounts.Account: the account, with the server's address and details.
//   - map[string]secrets.Secret: the server's token and the account token.
//   - error: [ErrNotLinked], or [plex.ErrUnreachable].
func (l *PlexLink) reach(
	ctx context.Context, server *plex.Resource,
) (accounts.Account, map[string]secrets.Secret, error) {
	account, err := l.token()
	if err != nil {
		return accounts.Account{}, nil, err
	}

	address, err := plex.Reach(ctx, l.http, l.clientID, server)
	if err != nil {
		return accounts.Account{}, nil, fmt.Errorf("reach %s: %w", server.Name, err)
	}

	extra := map[string]string{ExtraPlexClient: l.clientID, ExtraPlexMachine: server.ClientIdentifier}
	if l.base != plex.DefaultTV {
		extra[ExtraPlexTV] = l.base
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindPlex, Name: "", URL: address, User: "",
		Server: accounts.KindPlex, Extra: extra,
		Fields: nil, ID: 0, InSearch: true,
	}

	fields := map[string]secrets.Secret{FieldPlexToken: secrets.New(server.AccessToken), FieldPlexAccount: account}

	return acct, fields, nil
}

// setPIN keeps the PIN and when it expires, counted from now.
//
// Parameters:
//   - pin: the PIN.
func (l *PlexLink) setPIN(pin plex.PIN) {
	l.pin = pin
	if pin.ExpiresIn > 0 {
		l.expires = time.Now().Add(l.ExpiresIn())
	}
}

// token returns the account token of an approved link.
//
// Returns:
//   - secrets.Secret: the token.
//   - error: [ErrNotLinked] before approval or after the token was dropped.
func (l *PlexLink) token() (secrets.Secret, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.account.Empty() {
		return secrets.Secret{}, ErrNotLinked
	}

	return l.account, nil
}

// waitEnded returns why a wait ended without approval: the PIN expired, or ctx ended.
//
// Parameters:
//   - ctx: the wait's context, which ended.
//
// Returns:
//   - error: [ErrLinkExpired], or the cancellation of ctx.
func (l *PlexLink) waitEnded(ctx context.Context) error {
	if !l.expires.IsZero() && errors.Is(ctx.Err(), context.DeadlineExceeded) && !time.Now().Before(l.expires) {
		return ErrLinkExpired
	}

	return fmt.Errorf("finish Plex sign-in: %w", ctx.Err())
}

// PlexChoices returns the servers to offer the user after a sign-in: the ones the account
// owns, or every server when it owns none, since servers shared with the account list beside
// its own.
//
// Parameters:
//   - servers: the account's servers, from [PlexLink.Servers].
//
// Returns:
//   - []plex.Resource: the servers to offer, in the order given.
func PlexChoices(servers []plex.Resource) []plex.Resource {
	owned := make([]plex.Resource, 0, len(servers))

	for i := range servers {
		if servers[i].Owned {
			owned = append(owned, servers[i])
		}
	}

	if len(owned) == 0 {
		return slices.Clone(servers)
	}

	return owned
}

// newPlexLink returns a link that talks to plex.tv at base as clientID, before its PIN.
//
// Parameters:
//   - client: the HTTP client.
//   - base: plex.tv's address.
//   - clientID: the client identifier.
//
// Returns:
//   - *PlexLink: the link.
//   - error: a base address that does not parse.
func newPlexLink(client *http.Client, base, clientID string) (*PlexLink, error) {
	tv, err := plex.NewTV(client, base, clientID)
	if err != nil {
		return nil, fmt.Errorf("start Plex sign-in: %w", err)
	}

	return &PlexLink{
		tv: tv, http: client, expires: time.Time{}, account: secrets.Secret{}, base: base, clientID: clientID,
		pin: plex.PIN{Code: "", ID: 0, ExpiresIn: 0}, mu: sync.Mutex{},
	}, nil
}
