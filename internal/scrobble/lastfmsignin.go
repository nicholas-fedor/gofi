// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// lastfmFlow is a Last.fm sign-in with the user's own API account. Its first step shows the page
// where the user allows gofi. Its next step asks Last.fm whether the user did, until Last.fm
// hands out the session or the request token runs out. The API account stays inside the flow
// until the flow is done or closed. It is safe for concurrent use.
type lastfmFlow struct {
	// issued is when Last.fm handed out the request token.
	issued time.Time
	// client calls Last.fm with the API account, or is nil once the flow is closed.
	client *lastfm.Client
	// key is the API key.
	key secrets.Secret
	// secret is the shared secret.
	secret secrets.Secret
	// token is the request token the user allows.
	token string
	// poll is how often the flow asks Last.fm whether the user allowed gofi.
	poll time.Duration
	// mu guards the fields above.
	mu sync.Mutex
	// shown reports whether the flow showed the page.
	shown bool
}

// Timing of a Last.fm sign-in.
const (
	// lastfmPollEvery is how often a sign-in asks Last.fm whether the user allowed gofi.
	lastfmPollEvery = 2 * time.Second
	// lastfmTokenLife is how long a Last.fm request token lasts, which bounds the wait.
	lastfmTokenLife = time.Hour
)

// The sign-in method of Last.fm and its fields.
const (
	// MethodAPIAccount signs in to Last.fm with the user's own API account.
	MethodAPIAccount = "api-account"
	// FieldAPIKey is the API key of the user's Last.fm API account.
	FieldAPIKey = "api-key"
	// FieldSharedSecret is the shared secret of the user's Last.fm API account.
	FieldSharedSecret = "shared-secret"
)

// ErrFlowClosed is returned by a sign-in whose flow was closed.
var ErrFlowClosed = errors.New("the sign-in was dropped")

var _ signin.Flow = (*lastfmFlow)(nil)

// Begin asks Last.fm for a request token with the user's API account. The flow then shows the
// page where the user allows gofi and waits for that, for up to an hour.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: [MethodAPIAccount].
//   - in: the API key and the shared secret.
//   - client: sends the requests.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], a refusal matching [lastfm.ErrSignIn], or the call
//     failure.
//
//nolint:ireturn // The flow is the sign-in contract.
func (s lastfmService) Begin(
	ctx context.Context, method string, in *signin.Inputs, client *http.Client,
) (signin.Flow, error) {
	if method != MethodAPIAccount {
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	key, secret := in.Secrets[FieldAPIKey], in.Secrets[FieldSharedSecret]

	api, err := lastfm.New(s.root, key, secret, client)
	if err != nil {
		return nil, fmt.Errorf("last.fm: %w", err)
	}

	token, err := api.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("log in to Last.fm: %w", err)
	}

	return &lastfmFlow{
		issued: time.Now(), client: api, key: key, secret: secret, token: token, poll: s.poll, mu: sync.Mutex{},
		shown: false,
	}, nil
}

// Methods lists the one way to sign in: the user's own API account.
//
// Returns:
//   - []signin.Method: the method.
func (lastfmService) Methods() []signin.Method {
	return []signin.Method{{
		Name: MethodAPIAccount, Label: "API account", Page: "", Redirect: "", Fields: []signin.Field{
			{Name: FieldAPIKey, Label: "API key", Secret: true, Optional: false, EditRequired: false, Kept: false},
			{
				Name: FieldSharedSecret, Label: "shared secret", Secret: true, Optional: false,
				EditRequired: false, Kept: false,
			},
		},
	}}
}

// Close drops the API account and the token.
//
// Returns:
//   - error: always nil.
func (f *lastfmFlow) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.client, f.key, f.secret, f.token = nil, secrets.Secret{}, secrets.Secret{}, ""

	return nil
}

// Next shows the page where the user allows gofi, as a [signin.Prompt]. The step after asks
// Last.fm whether the user did at once, and then once every poll, until Last.fm hands out the
// session or the request token runs out.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - signin.Step: the page, then [signin.Done] with the account and its credentials by item.
//   - error: [ErrFlowClosed], the end of ctx or of the token's life, or a call failure other than
//     the user not having allowed gofi yet.
//
//nolint:ireturn // Each step has its own type.
func (f *lastfmFlow) Next(ctx context.Context) (signin.Step, error) {
	f.mu.Lock()

	client, token, shown, issued := f.client, f.token, f.shown, f.issued

	f.shown = true
	f.mu.Unlock()

	if client == nil {
		return nil, ErrFlowClosed
	}

	if !shown {
		return signin.Prompt{
			Listening: nil, Paste: nil, Code: "", URL: client.AuthorizeURL(token).Reveal(), Redirect: "",
			Expires: lastfmTokenLife,
		}, nil
	}

	ctx, cancel := context.WithDeadline(ctx, issued.Add(lastfmTokenLife))
	defer cancel()

	session, err := f.wait(ctx, client, token)
	if err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.client == nil {
		return nil, ErrFlowClosed
	}

	return signin.Done{Result: signin.Result{
		Secrets: map[string]secrets.Secret{
			itemLastfmKey: f.key, itemLastfmSecret: f.secret, itemLastfmSession: session.Key,
		},
		Extra: nil, Name: "", URL: "", User: session.User, Software: "", Summary: "", Albums: 0,
	}}, nil
}

// wait asks Last.fm whether the user allowed gofi at once, and then once every poll, until
// Last.fm hands out the session or ctx ends.
//
// Parameters:
//   - ctx: bounds the wait.
//   - client: calls Last.fm with the API account.
//   - token: the request token.
//
// Returns:
//   - lastfm.Session: the account and its session key.
//   - error: the end of ctx, or a call failure other than the user not having allowed gofi yet.
func (f *lastfmFlow) wait(ctx context.Context, client *lastfm.Client, token string) (lastfm.Session, error) {
	ticker := time.NewTicker(f.poll)
	defer ticker.Stop()

	for {
		session, err := client.Session(ctx, token)

		switch {
		case err == nil:
			return session, nil
		case !errors.Is(err, lastfm.ErrNotAllowed):
			return lastfm.Session{}, fmt.Errorf("log in to Last.fm: %w", err)
		default:
			// The user has not allowed gofi yet.
		}

		select {
		case <-ctx.Done():
			return lastfm.Session{}, fmt.Errorf("wait for Last.fm: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
