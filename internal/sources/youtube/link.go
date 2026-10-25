// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// GoogleLink is a sign-in to a Google account through the OAuth device flow, with the user's own
// client: the code waiting for the user to enter it, then the refresh token and the channel the
// approval brings, which only the link holds until a source is added or signed in again. It is
// safe for concurrent use.
type GoogleLink struct {
	// client is the user's OAuth client.
	client *google.Client
	// device is the sign-in waiting for the user.
	device *google.Device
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
	// ErrNoClient is returned when the client ID or the client secret is empty.
	ErrNoClient = errors.New("a client ID and a client secret are needed")
	// ErrNotApproved is returned when a link is asked for what only an approved one has.
	ErrNotApproved = errors.New("the Google sign-in was not approved")
	// googleFields are the credential fields of a Google account, which the secrets store keeps.
	googleFields = []string{FieldClientID, FieldClientSecret, FieldRefreshToken}
)

// StartGoogle starts a sign-in to a Google account with the user's OAuth client, of the TVs and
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
//   - *GoogleLink: the sign-in, whose code the user enters at [GoogleLink.Page].
//   - error: [ErrNoClient], [google.ErrInvalidClient], or the call failure.
func StartGoogle(
	ctx context.Context, client *http.Client, base string, id, secret secrets.Secret,
) (*GoogleLink, error) {
	if strings.TrimSpace(id.Reveal()) == "" || strings.TrimSpace(secret.Reveal()) == "" {
		return nil, ErrNoClient
	}

	id, secret = secrets.New(strings.TrimSpace(id.Reveal())), secrets.New(strings.TrimSpace(secret.Reveal()))

	oauth := google.NewClient(client, base, id, secret)

	device, err := oauth.StartDevice(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The google package says what failed.
	}

	return &GoogleLink{
		client: oauth, device: device, refresh: secrets.Secret{}, id: id, secret: secret, channel: "",
		mu: sync.Mutex{},
	}, nil
}

// StartGoogleAgain starts a new sign-in to a Google account with the OAuth client the account
// keeps, for an account whose sign-in Google no longer accepts.
//
// Parameters:
//   - ctx: bounds the reads and the call.
//   - client: the HTTP client.
//   - base: the base URL of a server with Google's paths, or "" for Google.
//   - creds: the secrets store with the account's client.
//   - acct: the account.
//
// Returns:
//   - *GoogleLink: the sign-in.
//   - error: [secrets.ErrNotFound] for a client the store does not hold, or as [StartGoogle]
//     returns.
func StartGoogleAgain(
	ctx context.Context, client *http.Client, base string, creds secrets.Store, acct *accounts.Account,
) (*GoogleLink, error) {
	id, err := creds.Get(ctx, secrets.Item(acct.ID, FieldClientID))
	if err != nil {
		return nil, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	secret, err := creds.Get(ctx, secrets.Item(acct.ID, FieldClientSecret))
	if err != nil {
		return nil, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	return StartGoogle(ctx, client, base, id, secret)
}

// AddAnonymous records a YouTube source that reads YouTube as an anonymous viewer, and keeps no
// credentials, so the secrets store is never opened.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - name: the source name.
//
// Returns:
//   - accounts.Account: the account.
//   - error: as [accounts.Add] returns.
func AddAnonymous(ctx context.Context, db *store.Store, name string) (accounts.Account, error) {
	login := Login{Cookies: nil, Channel: "", Google: false}
	acct := newAccount(name, &login)

	return accounts.Add(ctx, db, nil, &acct, nil) //nolint:wrapcheck // accounts errors say what failed.
}

// AddCookies records a YouTube source whose yt-dlp reads the user's YouTube session from a
// browser. Only the browser and the profile are recorded, as account details, and the secrets
// store is never opened.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - name: the source name.
//   - cookies: the browser and profile, from [browsers.NewCookies] or [browsers.ParseCookies].
//
// Returns:
//   - accounts.Account: the account.
//   - error: as [accounts.Add] returns.
func AddCookies(ctx context.Context, db *store.Store, name string, cookies browsers.Cookies) (accounts.Account, error) {
	login := Login{Cookies: &cookies, Channel: "", Google: false}
	acct := newAccount(name, &login)

	return accounts.Add(ctx, db, nil, &acct, nil) //nolint:wrapcheck // accounts errors say what failed.
}

// Add records a YouTube source of the approved account, and with cookies, one whose yt-dlp also
// reads the user's YouTube session from a browser. The client ID, the client secret and the
// refresh token go to the secrets store, one item each, the channel name is the account's user,
// the browser and profile are account details, and the link forgets the refresh token after.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the source name.
//   - cookies: the browser and profile, from [browsers.NewCookies] or [browsers.ParseCookies], or nil for a
//     source that reads no browser's cookies.
//
// Returns:
//   - accounts.Account: the account.
//   - error: [ErrNotApproved], or as [accounts.Add] returns.
func (l *GoogleLink) Add(
	ctx context.Context, db *store.Store, creds secrets.Store, name string, cookies *browsers.Cookies,
) (accounts.Account, error) {
	fields, channel, err := l.approved()
	if err != nil {
		return accounts.Account{}, err
	}

	login := Login{Cookies: cloneCookies(cookies), Channel: channel, Google: true}
	acct := newAccount(name, &login)

	added, err := accounts.Add(ctx, db, creds, &acct, fields)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors say what failed.
	}

	l.forget()

	return added, nil
}

// Channel returns the name of the approved account's YouTube channel.
//
// Returns:
//   - string: the name, or "" before approval or for an account without a channel.
func (l *GoogleLink) Channel() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.channel
}

// Code returns the code the user enters, as Google gives it.
//
// Returns:
//   - string: such as GQVQ-JKEC.
func (l *GoogleLink) Code() string {
	return l.device.UserCode
}

// Expires returns when the code stops working.
//
// Returns:
//   - [time.Time]: the time.
func (l *GoogleLink) Expires() time.Time {
	return l.device.Expires
}

// Page returns where the user enters the code, without its scheme, as the copy shows it.
//
// Returns:
//   - string: such as www.google.com/device.
func (l *GoogleLink) Page() string {
	page := strings.TrimPrefix(l.device.URL, "https://")

	return strings.TrimPrefix(page, "http://")
}

// Relink stores the approved account's new sign-in for a YouTube source that exists, as
// [GoogleLink.RelinkWith] does, keeping the browser cookies the source reads, if any, as a
// source signed in to again from its card does.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrNotApproved], or as [accounts.Relink] returns.
func (l *GoogleLink) Relink(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account,
) (accounts.Account, error) {
	// An account that records a sign-in gofi cannot read keeps no cookies.
	was, err := LoginOf(acct)
	if err != nil {
		was = Login{Cookies: nil, Channel: "", Google: false}
	}

	return l.RelinkWith(ctx, db, creds, acct, was.Cookies)
}

// RelinkWith stores the approved account's new sign-in for a YouTube source that exists, keeping
// its ID, its name and its songs in the queue, and has it read the library through the Google
// account, with the channel name as its user, and read the browser cookies given, or none. The
// link forgets the refresh token after.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source.
//   - cookies: the browser and profile the source reads cookies from, from [browsers.NewCookies] or
//     [browsers.ParseCookies], or nil for none.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrNotApproved], or as [accounts.Relink] returns.
func (l *GoogleLink) RelinkWith(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, cookies *browsers.Cookies,
) (accounts.Account, error) {
	fields, channel, err := l.approved()
	if err != nil {
		return accounts.Account{}, err
	}

	login := Login{Cookies: cloneCookies(cookies), Channel: channel, Google: true}

	relinked := *acct

	relinked.User, relinked.Extra = channel, login.extra()

	stored, err := accounts.Relink(ctx, db, creds, &relinked, fields)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors say what failed.
	}

	l.forget()

	return stored, nil
}

// Wait waits for the user to approve the sign-in, then reads the account's channel name.
//
// Parameters:
//   - ctx: bounds the wait and the call.
//   - poll: how long to wait between checks, or 0 for as long as Google asks.
//
// Returns:
//   - error: [google.ErrDenied], [google.ErrCodeExpired], [google.ErrInvalidClient],
//     [google.ErrAPIDisabled], the cause of ctx, or the call failure.
func (l *GoogleLink) Wait(ctx context.Context, poll time.Duration) error {
	token, err := l.client.Wait(ctx, l.device, poll)
	if err != nil {
		return err //nolint:wrapcheck // The google package says what failed.
	}

	channel, err := l.client.Session(&token).Channel(ctx)
	if err != nil {
		return err //nolint:wrapcheck // The google package says what failed.
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.refresh, l.channel = token.Refresh, channel.Title

	return nil
}

// approved returns the credentials of the approved sign-in.
//
// Returns:
//   - map[string]secrets.Secret: the client ID, the client secret and the refresh token.
//   - string: the channel name.
//   - error: [ErrNotApproved] before approval.
func (l *GoogleLink) approved() (map[string]secrets.Secret, string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.refresh.Empty() {
		return nil, "", ErrNotApproved
	}

	return map[string]secrets.Secret{
		FieldClientID: l.id, FieldClientSecret: l.secret, FieldRefreshToken: l.refresh,
	}, l.channel, nil
}

// forget drops the refresh token, which the secrets store keeps from now on.
func (l *GoogleLink) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.refresh = secrets.Secret{}
}

// newAccount returns a YouTube account, in search, with the details that record its sign-in.
//
// Parameters:
//   - name: the source name.
//   - login: the sign-in.
//
// Returns:
//   - accounts.Account: the account, for [accounts.Add] to fill in.
func newAccount(name string, login *Login) accounts.Account {
	return accounts.Account{
		Added: time.Time{}, Kind: accounts.KindYouTube, Name: name, URL: Home, User: login.Channel, Server: "",
		Extra: login.extra(), Fields: nil, ID: 0, InSearch: true,
	}
}
