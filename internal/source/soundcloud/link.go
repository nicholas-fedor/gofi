// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// Link is a sign-in to a SoundCloud account with the user's own app. It holds the link to
// SoundCloud's sign-in page and the loopback listener that waits for the browser. Once approved,
// it holds the refresh token and the username, which only the link holds until a source is added
// or signed in again. [Link.Wait] and [Link.Paste] may run at once. The first to approve the
// sign-in wins, and the code is traded once. The other returns nil from then on, and a Wait still
// waiting ends at once. It is safe for concurrent use.
type Link struct {
	// app is the user's app.
	app *auth.Client
	// http sends the API's requests.
	http *http.Client
	// listener waits for the browser, or is nil when the redirect address could not be bound.
	listener *auth.Listener
	// listenErr is why the redirect address could not be bound, or nil.
	listenErr error
	// redirect is the redirect address.
	redirect *url.URL
	// approved is closed once the sign-in is approved.
	approved chan struct{}
	// keeper holds the refresh token once approved.
	keeper *oauth.MemoryKeeper
	// pkce is the sign-in's proof key and state.
	pkce auth.PKCE
	// base is the API's address.
	base string
	// id is the client ID.
	id secrets.Secret
	// secret is the client secret.
	secret secrets.Secret
	// user is the account's username once approved, or "".
	user string
	// mu lets one approval run at a time, and guards user.
	mu sync.Mutex
}

var (
	// ErrNoClient is returned when the client ID or the client secret is empty.
	ErrNoClient = errors.New("a client ID and a client secret are needed")
	// ErrNotApproved is returned when a link is asked for what only an approved one has.
	ErrNotApproved = errors.New("the SoundCloud sign-in was not approved")
)

// Start starts a sign-in to a SoundCloud account with the user's app, listening on
// [auth.ListenAddress] for the browser. A redirect address another program holds
// leaves the sign-in to a pasted address alone, as [Link.Listening] says. It sends no request.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - client: the HTTP client.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//   - id: the client ID.
//   - secret: the client secret.
//
// Returns:
//   - *Link: the sign-in, whose link the user opens, and which the caller closes.
//   - error: [ErrNoClient].
func Start(ctx context.Context, client *http.Client, base string, id, secret secrets.Secret) (*Link, error) {
	return StartAt(ctx, client, base, id, secret, auth.ListenAddress)
}

// StartAt starts a sign-in as [Start] does, but listens on another loopback address, such as
// 127.0.0.1:0 for a free port. The redirect address then names the port.
//
// Parameters:
//   - ctx: bounds binding the address.
//   - client: the HTTP client.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//   - id: the client ID.
//   - secret: the client secret.
//   - listen: the loopback address to listen on.
//
// Returns:
//   - *Link: the sign-in, which the caller closes.
//   - error: [ErrNoClient].
func StartAt(
	ctx context.Context, client *http.Client, base string, id, secret secrets.Secret, listen string,
) (*Link, error) {
	id, secret = secrets.New(strings.TrimSpace(id.Reveal())), secrets.New(strings.TrimSpace(secret.Reveal()))
	if id.Empty() || secret.Empty() {
		return nil, ErrNoClient
	}

	redirect, err := auth.RedirectFor(listen)
	if err != nil {
		return nil, err //nolint:wrapcheck // The oauth package names the address.
	}

	link := &Link{
		app: nil, http: client, listener: nil, listenErr: nil, redirect: redirect, approved: make(chan struct{}),
		keeper: &oauth.MemoryKeeper{}, pkce: auth.NewPKCE(), base: "", id: id,
		secret: secret, user: "", mu: sync.Mutex{},
	}

	link.listener, link.listenErr = auth.Listen(ctx, listen)
	if link.listenErr == nil {
		link.redirect = link.listener.Redirect()
	}

	endpoints, api := addresses(base)

	link.base = api
	link.app = auth.NewClient(client, endpoints, id, secret, link.redirect.String())

	return link, nil
}

// Close stops listening for the browser. Closing it again does nothing.
//
// Returns:
//   - error: always nil.
func (l *Link) Close() error {
	if l.listener != nil {
		_ = l.listener.Close()
	}

	return nil
}

// Listening reports why the sign-in does not listen for the browser, such as a redirect
// address another program holds, which leaves it to a pasted address.
//
// Returns:
//   - error: the failure to bind the redirect address, or nil while gofi listens.
func (l *Link) Listening() error {
	return l.listenErr
}

// Paste takes the address the browser ended on, as the user pastes it when the browser runs on
// another machine. It checks the address as the listener checks the browser's request, and
// trades its code.
//
// Parameters:
//   - ctx: bounds the trade and the account's read.
//   - address: the address, such as http://127.0.0.1:8765/callback?code=...&state=....
//
// Returns:
//   - error: nil once approved, by this paste or a [Link.Wait] before it, or as [auth.Pasted]
//     and the trade return.
func (l *Link) Paste(ctx context.Context, address string) error {
	if l.done() {
		return nil
	}

	code, err := auth.Pasted(address, l.redirect, l.pkce.State)
	if err != nil {
		return err //nolint:wrapcheck // The oauth package says what is wrong with the address.
	}

	return l.approve(ctx, code)
}

// Redirect returns the redirect address to register with the app.
//
// Returns:
//   - string: such as http://127.0.0.1:8765/callback.
func (l *Link) Redirect() string {
	return l.redirect.String()
}

// URL returns the link to SoundCloud's sign-in page that the user opens.
//
// Returns:
//   - string: the link, which carries the client ID, the challenge and the state, and no secret.
func (l *Link) URL() string {
	return l.app.AuthorizeURL(l.pkce)
}

// User returns the username of the approved account.
//
// Returns:
//   - string: the username, or "" before approval.
func (l *Link) User() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.user
}

// Wait waits for the browser to reach the redirect address. It checks the browser's request and
// trades its code. A paste that approves the sign-in first ends the wait. Without a listener, it
// waits for a paste alone.
//
// Parameters:
//   - ctx: bounds the wait, the trade and the account's read.
//
// Returns:
//   - error: nil once approved, as [auth.Listener.Wait] and the trade return, or the cause of
//     ctx.
func (l *Link) Wait(ctx context.Context) error {
	if l.listener == nil {
		select {
		case <-l.approved:
			return nil
		case <-ctx.Done():
			return fmt.Errorf("wait for the SoundCloud sign-in: %w", context.Cause(ctx))
		}
	}

	waitCtx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	wg.Go(func() {
		select {
		case <-l.approved:
			cancel()
		case <-waitCtx.Done():
		}
	})

	code, err := l.listener.Wait(waitCtx, l.pkce.State)

	cancel()
	wg.Wait()

	switch {
	case l.done():
		return nil
	case err != nil:
		return err //nolint:wrapcheck // The oauth package says what failed.
	default:
		return l.approve(ctx, code)
	}
}

// approve trades a code for the account's tokens once and reads the account's username.
//
// Parameters:
//   - ctx: bounds the trade and the read.
//   - code: the code.
//
// Returns:
//   - error: nil once approved, or the trade's or the read's failure.
func (l *Link) approve(ctx context.Context, code secrets.Secret) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.done() {
		return nil
	}

	token, err := l.app.Exchange(ctx, code, l.pkce.Verifier)
	if err != nil {
		return err //nolint:wrapcheck // The oauth package says what failed.
	}

	_ = l.keeper.Keep(ctx, token.Refresh) //nolint:errcheck // Memory takes it.

	reader, err := newAPI(l.http, oauth.NewSession(l.app, l.keeper, &token), l.base)
	if err != nil {
		return err
	}

	var me account

	err = reader.get(ctx, reader.path(nil, "me"), &me)
	if err != nil {
		return fmt.Errorf("read the SoundCloud account: %w", err)
	}

	l.user = me.Username

	close(l.approved)

	return nil
}

// credentials returns the approved sign-in's credentials.
//
// Parameters:
//   - ctx: bounds reading the refresh token from memory.
//
// Returns:
//   - map[string]secrets.Secret: the client ID, the client secret and the refresh token.
//   - string: the username.
//   - error: [ErrNotApproved] before approval.
func (l *Link) credentials(ctx context.Context) (map[string]secrets.Secret, string, error) {
	refresh, _ := l.keeper.Stored(ctx) //nolint:errcheck // Memory always answers.
	if !l.done() || refresh.Empty() {
		return nil, "", ErrNotApproved
	}

	return map[string]secrets.Secret{
		signin.FieldClientID: l.id, signin.FieldClientSecret: l.secret,
		signin.FieldRefreshToken: refresh,
	}, l.User(), nil
}

// done reports whether the sign-in is approved.
//
// Returns:
//   - bool: whether it is.
func (l *Link) done() bool {
	select {
	case <-l.approved:
		return true
	default:
		return false
	}
}

// forget drops the refresh token, which the secrets store keeps once a source keeps the sign-in.
func (l *Link) forget() {
	l.keeper.Drop()
}

// StartAgain starts a new sign-in for an account whose sign-in SoundCloud no longer accepts. It
// uses the app the account keeps. It listens on the loopback address of the redirect address the
// account signed in with.
//
// Parameters:
//   - ctx: bounds the reads and binding the address.
//   - client: the HTTP client.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//   - creds: the secrets store with the account's app.
//   - acct: the account.
//
// Returns:
//   - *Link: the sign-in, which the caller closes.
//   - error: [secrets.ErrNotFound] for an app the store does not hold, or as [StartAt] returns.
func StartAgain(
	ctx context.Context, client *http.Client, base string, creds secrets.Store, acct *accounts.Account,
) (*Link, error) {
	id, err := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldClientID))
	if err != nil {
		return nil, fmt.Errorf("read the app of %s: %w", acct.Name, err)
	}

	secret, err := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldClientSecret))
	if err != nil {
		return nil, fmt.Errorf("read the app of %s: %w", acct.Name, err)
	}

	listen := auth.ListenAddress

	redirect, parseErr := url.Parse(redirectOf(acct))
	if parseErr == nil && redirect.Host != "" {
		listen = redirect.Host
	}

	return StartAt(ctx, client, base, id, secret, listen)
}
