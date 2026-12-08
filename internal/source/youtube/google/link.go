// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// Link is a sign-in to a Google account through the OAuth device flow, with the user's own
// client. It holds the code waiting for the user to enter it. Then it holds the refresh token and
// the channel the approval brings. Only the link holds them until a source is added or signed in
// again. It is safe for concurrent use.
type Link struct {
	// client is the user's OAuth client.
	client *Client
	// device is the sign-in waiting for the user.
	device *deviceSignIn
	// refresh is the refresh token once the user approved, or empty before.
	refresh secrets.Secret
	// id is the OAuth client ID.
	id secrets.Secret
	// secret is the OAuth client secret.
	secret secrets.Secret
	// channel is the account's channel name once the user approved, or "".
	channel string
	// mu guards refresh and channel.
	mu sync.Mutex
}

var (
	// errNoClient is returned when the client ID or the client secret is empty.
	errNoClient = errors.New("a client ID and a client secret are needed")
	// errNotApproved is returned when a link is asked for what only an approved one has.
	errNotApproved = errors.New("the Google sign-in was not approved")
)

// Start starts a sign-in to a Google account with the user's OAuth client, of the TVs and
// Limited Input devices type, asking for the youtube.readonly scope alone.
//
// Parameters:
//   - ctx: bounds the call.
//   - client: the HTTP client.
//   - base: the base URL of a server with Google's paths, or "" for Google.
//   - id: the OAuth client ID.
//   - secret: the OAuth client secret.
//
// Returns:
//   - *Link: the sign-in, whose code the user enters on the page Google names.
//   - error: a refusal of an empty client ID or secret, a refusal of the OAuth client, or the call
//     failure.
func Start(ctx context.Context, client *http.Client, base string, id, secret secrets.Secret) (*Link, error) {
	if strings.TrimSpace(id.Reveal()) == "" || strings.TrimSpace(secret.Reveal()) == "" {
		return nil, errNoClient
	}

	id, secret = secrets.New(strings.TrimSpace(id.Reveal())), secrets.New(strings.TrimSpace(secret.Reveal()))

	app := NewClient(client, base, id, secret)

	device, err := app.startDevice(ctx)
	if err != nil {
		return nil, err
	}

	return &Link{
		client: app, device: device, refresh: secrets.Secret{}, id: id, secret: secret, channel: "",
		mu: sync.Mutex{},
	}, nil
}

// StartAgain starts a new sign-in to a Google account with the OAuth client the account keeps,
// for an account whose sign-in Google no longer accepts.
//
// Parameters:
//   - ctx: bounds the reads and the call.
//   - client: the HTTP client.
//   - base: the base URL of a server with Google's paths, or "" for Google.
//   - creds: the secrets store with the account's client.
//   - acct: the account.
//
// Returns:
//   - *Link: the sign-in.
//   - error: [secrets.ErrNotFound] for a client the store does not have, a refusal of an empty
//     client ID or secret, a refusal of the OAuth client, or the call failure.
func StartAgain(
	ctx context.Context, client *http.Client, base string, creds secrets.Store, acct *accounts.Account,
) (*Link, error) {
	id, err := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldClientID))
	if err != nil {
		return nil, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	secret, err := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldClientSecret))
	if err != nil {
		return nil, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	return Start(ctx, client, base, id, secret)
}

// Approved returns the credentials of the approved sign-in.
//
// Returns:
//   - map[string]secrets.Secret: the client ID, the client secret and the refresh token.
//   - string: the channel name.
//   - error: an error before approval.
func (l *Link) Approved() (map[string]secrets.Secret, string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.refresh.Empty() {
		return nil, "", errNotApproved
	}

	return map[string]secrets.Secret{
		signin.FieldClientID: l.id, signin.FieldClientSecret: l.secret,
		signin.FieldRefreshToken: l.refresh,
	}, l.channel, nil
}

// Code returns the code the user enters, as Google gives it.
//
// Returns:
//   - string: such as GQVQ-JKEC.
func (l *Link) Code() string {
	return l.device.UserCode
}

// Expires returns when the code stops working.
//
// Returns:
//   - [time.Time]: the time.
func (l *Link) Expires() time.Time {
	return l.device.Expires
}

// Forget drops the refresh token, which the secrets store keeps from then on.
func (l *Link) Forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.refresh = secrets.Secret{}
}

// Page returns where the user enters the code, without its scheme, as the copy shows it.
//
// Returns:
//   - string: such as www.google.com/device.
func (l *Link) Page() string {
	page := strings.TrimPrefix(l.device.URL, "https://")

	return strings.TrimPrefix(page, "http://")
}

// Wait waits for the user to approve the sign-in, checking as often as Google asks, then reads
// the account's channel name.
//
// Parameters:
//   - ctx: bounds the wait and the call.
//
// Returns:
//   - error: a failure for a sign-in the user denied, a failure for an expired code, a refusal of
//     the OAuth client, a failure for the YouTube Data API turned off in the project, the cause of
//     ctx, or the call failure.
func (l *Link) Wait(ctx context.Context) error {
	token, err := l.client.waitDevice(ctx, l.device)
	if err != nil {
		return err
	}

	// The access token the approval gave is fresh. The lookup renews no token for the keeper to
	// store.
	channel, err := l.client.Session(&oauth.MemoryKeeper{}, &token).Channel(ctx)
	if err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.refresh, l.channel = token.Refresh, channel.Title

	return nil
}
