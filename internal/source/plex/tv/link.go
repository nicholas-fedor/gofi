// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tv

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// pinLink is a plex.tv sign-in. It holds the PIN waiting for the user to approve it and then the
// account token it brings, which only the link has until a server is added or the link is dropped.
// It is safe for concurrent use.
type pinLink struct {
	// tv talks to plex.tv as the client the sign-in belongs to.
	tv *TV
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
	// pin is what the user approves.
	pin pinCode
	// mu guards account.
	mu sync.Mutex
}

// LinkPage is where the user enters the code of a link PIN.
const LinkPage = "https://plex.tv/link"

// The details a sign-in keeps for a Plex source.
const (
	// FieldToken is the credential field holding the server's access token.
	FieldToken = "token"
	// FieldAccount is the credential field holding the account token.
	FieldAccount = "account"
	// ExtraClient is the extra detail holding gofi's client identifier.
	ExtraClient = "clientId"
	// ExtraMachine is the extra detail holding the server's machine identifier.
	ExtraMachine = "machineId"
	// ExtraUser is the extra detail holding the ID of the plex.tv user who linked the server.
	ExtraUser = "userId"
	// ExtraTV overrides the plex.tv address, for tests.
	ExtraTV = "plexTv"
)

// Plex sign-in failures.
var (
	// errLinkExpired is returned by a wait when the PIN expired before the user approved it, and
	// matches [signin.ErrCodeExpired].
	errLinkExpired = signin.Failure("the Plex code expired", signin.ErrCodeExpired)
	// errNotLinked is returned when a link is asked for what only an approved one has.
	errNotLinked = errors.New("the Plex sign-in was not approved")
)

// startLink starts a plex.tv sign-in with a kind of code. The user enters a short one at
// [LinkPage], or approves a long one through a link.
//
// Parameters:
//   - ctx: bounds the call.
//   - client: the HTTP client.
//   - base: plex.tv's address, such as [DefaultTV].
//   - clientID: the client identifier, which names gofi among the account's devices.
//   - kind: the kind of code.
//
// Returns:
//   - *pinLink: the sign-in.
//   - error: the call failure.
func startLink(ctx context.Context, client *http.Client, base, clientID string, kind codeKind) (*pinLink, error) {
	link, err := newLink(client, base, clientID)
	if err != nil {
		return nil, err
	}

	pin, err := link.tv.createPIN(ctx, kind)
	if err != nil {
		return nil, fmt.Errorf("start Plex sign-in: %w", err)
	}

	link.setPIN(pin)

	return link, nil
}

// authURL returns the page where the user approves a long code.
//
// Returns:
//   - string: the link to open in a browser.
func (l *pinLink) authURL() string {
	return l.tv.authURL(l.pin)
}

// code returns the code the user enters at [LinkPage].
//
// Returns:
//   - string: the code, such as K7Q4.
func (l *pinLink) code() string {
	return l.pin.Code
}

// expiresIn returns how long the PIN is valid after plex.tv made it.
//
// Returns:
//   - [time.Duration]: the time, or zero when plex.tv did not say or gave a negative time or one
//     too long for a Duration.
func (l *pinLink) expiresIn() time.Duration {
	life, ok := audio.FrameTime(int64(l.pin.ExpiresIn), 1)
	if !ok {
		return 0
	}

	return life
}

// forget drops the account token.
func (l *pinLink) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.account = secrets.Secret{}
}

// reach finds the best address of a server of the approved account, and asks plex.tv who the user is. It
// returns the account to keep for the server, without its name, and the account's credential fields.
//
// Parameters:
//   - ctx: bounds the checks.
//   - server: the server.
//
// Returns:
//   - accounts.Account: the account, with the server's address and details.
//   - map[string]secrets.Secret: the server's token and the account token.
//   - error: an error when the sign-in was not approved, [ErrUnreachable], or the failure to ask plex.tv.
func (l *pinLink) reach(
	ctx context.Context, server *Resource,
) (accounts.Account, map[string]secrets.Secret, error) {
	account, err := l.token()
	if err != nil {
		return accounts.Account{}, nil, err
	}

	address, err := bestAddress(ctx, l.http, l.clientID, server)
	if err != nil {
		return accounts.Account{}, nil, fmt.Errorf("reach %s: %w", server.Name, err)
	}

	userID, err := l.tv.userID(ctx, account)
	if err != nil {
		return accounts.Account{}, nil, fmt.Errorf("read the Plex user: %w", err)
	}

	extra := map[string]string{
		ExtraClient: l.clientID, ExtraMachine: server.ClientIdentifier, ExtraUser: userID,
	}
	if l.base != DefaultTV {
		extra[ExtraTV] = l.base
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindPlex, Name: "", URL: address, User: "",
		Server: accounts.KindPlex, Extra: extra,
		Fields: nil, ID: 0, Revision: 0, LibraryRevision: 0, InSearch: true,
	}

	fields := map[string]secrets.Secret{FieldToken: secrets.New(server.AccessToken), FieldAccount: account}

	return acct, fields, nil
}

// servers lists the Plex Media Servers the approved account has access to.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Resource: the servers.
//   - error: an error when the sign-in was not approved, or the call failure.
func (l *pinLink) servers(ctx context.Context) ([]Resource, error) {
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

// setPIN keeps the PIN and when it expires, counted from now.
//
// Parameters:
//   - pin: the PIN.
func (l *pinLink) setPIN(pin pinCode) {
	l.pin = pin
	if life := l.expiresIn(); life > 0 {
		l.expires = time.Now().Add(life)
	}
}

// token returns the account token of an approved link.
//
// Returns:
//   - secrets.Secret: the token.
//   - error: an error before approval or after the token was dropped.
func (l *pinLink) token() (secrets.Secret, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.account.Empty() {
		return secrets.Secret{}, errNotLinked
	}

	return l.account, nil
}

// wait checks every poll whether the user approved the PIN, and keeps the account token once they
// did.
//
// Parameters:
//   - ctx: bounds the wait, which stops when it ends.
//   - poll: how long to wait between checks.
//
// Returns:
//   - error: an error matching [signin.ErrCodeExpired] when the code expired, the cancellation of
//     ctx, or the call failure.
func (l *pinLink) wait(ctx context.Context, poll time.Duration) error {
	if !l.expires.IsZero() {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, l.expires)
		defer cancel()
	}

	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	for {
		account, err := l.tv.claim(ctx, l.pin)

		switch {
		case err == nil:
			l.mu.Lock()

			l.account = account
			l.mu.Unlock()

			return nil
		case ctx.Err() != nil:
			return l.waitEnded(ctx)
		case !errors.Is(err, errPending):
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

// waitEnded returns why a wait ended without approval, which is that the PIN expired or ctx ended.
//
// Parameters:
//   - ctx: the wait's context, which ended.
//
// Returns:
//   - error: an error matching [signin.ErrCodeExpired] when the code expired, or the cancellation
//     of ctx.
func (l *pinLink) waitEnded(ctx context.Context) error {
	if !l.expires.IsZero() && errors.Is(ctx.Err(), context.DeadlineExceeded) && !time.Now().Before(l.expires) {
		return errLinkExpired
	}

	return fmt.Errorf("finish Plex sign-in: %w", ctx.Err())
}

// newLink returns a link that talks to plex.tv at base as clientID, before its PIN.
//
// Parameters:
//   - client: the HTTP client.
//   - base: plex.tv's address.
//   - clientID: the client identifier.
//
// Returns:
//   - *pinLink: the link.
//   - error: a base address that does not parse.
func newLink(client *http.Client, base, clientID string) (*pinLink, error) {
	tv, err := NewTV(client, base, clientID)
	if err != nil {
		return nil, fmt.Errorf("start Plex sign-in: %w", err)
	}

	return &pinLink{
		tv: tv, http: client, expires: time.Time{}, account: secrets.Secret{}, base: base, clientID: clientID,
		pin: pinCode{Code: "", ID: 0, ExpiresIn: 0}, mu: sync.Mutex{},
	}, nil
}
