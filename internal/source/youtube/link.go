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

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// googleLink is a sign-in to a Google account through the OAuth device flow, with the user's own
// client. It holds the code waiting for the user to enter it. Then it holds the refresh token and
// the channel the approval brings. Only the link holds them until a source is added or signed in
// again. It is safe for concurrent use.
type googleLink struct {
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

// googleFlow is a Google sign-in under way. Its first step starts it and hands out the code, and
// its second waits for the user to approve it.
type googleFlow struct {
	// start starts the sign-in.
	start func(ctx context.Context) (*googleLink, error)
	// find looks for yt-dlp, which the source plays through.
	find func() (*ytdlp.Runner, error)
	// link is the sign-in once its first step started it, or nil.
	link *googleLink
	// cookies are the browser and profile the source reads cookies from beside the Google
	// account, or nil.
	cookies *browsers.Cookies
	// poll is how long the wait sleeps between checks.
	poll time.Duration
	// done reports whether the flow handed out its result.
	done bool
}

var (
	// ErrNoClient is returned when the client ID or the client secret is empty.
	ErrNoClient = errors.New("a client ID and a client secret are needed")
	// ErrNotApproved is returned when a link is asked for what only an approved one has.
	ErrNotApproved = errors.New("the Google sign-in was not approved")
)

// startGoogle starts a sign-in to a Google account with the user's OAuth client, of the TVs and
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
//   - *googleLink: the sign-in, whose code the user enters on the page Google names.
//   - error: [ErrNoClient], [youtubekind.ErrInvalidClient], or the call failure.
func startGoogle(
	ctx context.Context, client *http.Client, base string, id, secret secrets.Secret,
) (*googleLink, error) {
	if strings.TrimSpace(id.Reveal()) == "" || strings.TrimSpace(secret.Reveal()) == "" {
		return nil, ErrNoClient
	}

	id, secret = secrets.New(strings.TrimSpace(id.Reveal())), secrets.New(strings.TrimSpace(secret.Reveal()))

	app := google.NewClient(client, base, id, secret)

	device, err := app.StartDevice(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The google package says what failed.
	}

	return &googleLink{
		client: app, device: device, refresh: secrets.Secret{}, id: id, secret: secret, channel: "",
		mu: sync.Mutex{},
	}, nil
}

// startGoogleAgain starts a new sign-in to a Google account with the OAuth client the account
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
//   - *googleLink: the sign-in.
//   - error: [secrets.ErrNotFound] for a client the store does not hold, [ErrNoClient],
//     [youtubekind.ErrInvalidClient], or the call failure.
func startGoogleAgain(
	ctx context.Context, client *http.Client, base string, creds secrets.Store, acct *accounts.Account,
) (*googleLink, error) {
	id, err := creds.Get(ctx, secrets.Item(acct.ID, youtubekind.FieldClientID))
	if err != nil {
		return nil, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	secret, err := creds.Get(ctx, secrets.Item(acct.ID, youtubekind.FieldClientSecret))
	if err != nil {
		return nil, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	return startGoogle(ctx, client, base, id, secret)
}

// Code returns the code the user enters, as Google gives it.
//
// Returns:
//   - string: such as GQVQ-JKEC.
func (l *googleLink) Code() string {
	return l.device.UserCode
}

// Expires returns when the code stops working.
//
// Returns:
//   - [time.Time]: the time.
func (l *googleLink) Expires() time.Time {
	return l.device.Expires
}

// Page returns where the user enters the code, without its scheme, as the copy shows it.
//
// Returns:
//   - string: such as www.google.com/device.
func (l *googleLink) Page() string {
	page := strings.TrimPrefix(l.device.URL, "https://")

	return strings.TrimPrefix(page, "http://")
}

// Wait waits for the user to approve the sign-in, then reads the account's channel name.
//
// Parameters:
//   - ctx: bounds the wait and the call.
//   - poll: how long to wait between checks, or 0 for as long as Google asks.
//
// Returns:
//   - error: [youtubekind.ErrDenied], [youtubekind.ErrCodeExpired], [youtubekind.ErrInvalidClient],
//     [youtubekind.ErrAPIDisabled], the cause of ctx, or the call failure.
func (l *googleLink) Wait(ctx context.Context, poll time.Duration) error {
	token, err := l.client.Wait(ctx, l.device, poll)
	if err != nil {
		return err //nolint:wrapcheck // The google package says what failed.
	}

	// The access token the approval gave is fresh, so the lookup renews nothing to keep.
	channel, err := l.client.Session(&oauth.MemoryKeeper{}, &token).Channel(ctx)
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
func (l *googleLink) approved() (map[string]secrets.Secret, string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.refresh.Empty() {
		return nil, "", ErrNotApproved
	}

	return map[string]secrets.Secret{
		youtubekind.FieldClientID: l.id, youtubekind.FieldClientSecret: l.secret,
		youtubekind.FieldRefreshToken: l.refresh,
	}, l.channel, nil
}

// forget drops the refresh token, which the secrets store keeps from now on.
func (l *googleLink) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.refresh = secrets.Secret{}
}

// Close drops the refresh token, which only the sign-in holds until a source keeps it.
//
// Returns:
//   - error: nil.
func (f *googleFlow) Close() error {
	if f.link != nil {
		f.link.forget()
	}

	return nil
}

// Next takes the sign-in's next step. The first step finds yt-dlp and starts the sign-in. It
// hands out the code to enter. The second step waits for the approval, checking as often as
// Google asks or once every poll.
//
// Parameters:
//   - ctx: bounds the start, or the wait.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code and the page to enter it on, then
//     [signin.Done] with the OAuth client, the refresh token and the channel.
//   - error: [youtubekind.ErrNoYtdlp], [ErrNoClient], the call failure, such as a sign-in the user
//     refused or a code that expired, or [signin.ErrFlowDone] once the result was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *googleFlow) Next(ctx context.Context) (signin.Step, error) {
	switch {
	case f.done:
		return nil, signin.ErrFlowDone
	case f.link == nil:
		_, err := f.find()
		if err != nil {
			return nil, err
		}

		link, err := f.start(ctx)
		if err != nil {
			return nil, err
		}

		f.link = link

		return signin.Prompt{
			Listening: nil, Paste: nil, Code: link.Code(), URL: link.Page(), Redirect: "",
			Expires: time.Until(link.Expires()),
		}, nil
	default:
		err := f.link.Wait(ctx, f.poll)
		if err != nil {
			return nil, err
		}

		fields, channel, err := f.link.approved()
		if err != nil {
			return nil, err
		}

		f.done = true
		f.link.forget()

		login := youtubekind.Login{Cookies: f.cookies, Channel: channel, Google: true}

		return signin.Done{Result: result(&login, fields)}, nil
	}
}
