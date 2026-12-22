// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// flow is a Last.fm sign-in with the user's own API account.
//
// Its first step shows the page where the user allows gofi. Its next step asks Last.fm whether the
// user did, until Last.fm hands out the session or the request token runs out. The API account
// stays inside the flow until the flow is done or closed, which is safe for concurrent use.
type flow struct {
	// issued is when Last.fm handed out the request token.
	issued time.Time
	// client calls Last.fm with the API account, or is nil once the flow is closed.
	client *apiClient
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
	// pollEvery is how often a sign-in asks Last.fm whether the user allowed gofi.
	pollEvery = 2 * time.Second
	// tokenLife is how long a Last.fm request token lasts, which bounds the wait.
	tokenLife = time.Hour
)

// errFlowClosed is returned by a sign-in whose flow was closed.
var errFlowClosed = errors.New("the sign-in was dropped")

var _ signin.Flow = (*flow)(nil)

// Begin asks Last.fm for a request token with the user's API account. The flow then shows the page
// where the user allows gofi and waits for that, for up to an hour.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: [scrobble.MethodAPIAccount].
//   - in: the API key and the shared secret.
//   - client: sends the requests.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], a refusal matching [ErrSignIn], or the call
//     failure.
//
//nolint:ireturn // The flow is the sign-in contract.
func (s Service) Begin(
	ctx context.Context, method string, in *signin.Inputs, client *http.Client,
) (signin.Flow, error) {
	if method != scrobble.MethodAPIAccount {
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	key, secret := in.Secrets[scrobble.FieldAPIKey], in.Secrets[scrobble.FieldSharedSecret]

	api, err := newAPIClient(s.root, key, secret, client)
	if err != nil {
		return nil, fmt.Errorf("last.fm: %w", err)
	}

	token, err := api.token(ctx)
	if err != nil {
		return nil, fmt.Errorf("log in to Last.fm: %w", err)
	}

	return &flow{
		issued: time.Now(), client: api, key: key, secret: secret, token: token, poll: s.poll, mu: sync.Mutex{},
		shown: false,
	}, nil
}

// Methods lists the one way to sign in, the user's own API account.
//
// Returns:
//   - []signin.Method: the method.
func (Service) Methods() []signin.Method {
	return []signin.Method{{
		Name: scrobble.MethodAPIAccount, Label: "API account", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: scrobble.FieldAPIKey, Label: "API key", Secret: true, Optional: false, EditRequired: false,
				Kept: false,
			},
			{
				Name: scrobble.FieldSharedSecret, Label: "shared secret", Secret: true, Optional: false,
				EditRequired: false, Kept: false,
			},
		},
	}}
}

// Close drops the API account and the token.
//
// Returns:
//   - error: always nil.
func (f *flow) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.client, f.key, f.secret, f.token = nil, secrets.Secret{}, secrets.Secret{}, ""

	return nil
}

// Next shows the page where the user allows gofi, as a [signin.Prompt]. The step after asks Last.fm
// whether the user did at once, and then once every poll, until Last.fm hands out the session or
// the request token runs out.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - signin.Step: the page and then [signin.Done] with the account and its credentials by item.
//   - error: the failure of a dropped sign-in, the end of ctx or of the token's life, or a call failure other than
//     the user not having allowed gofi yet.
//
//nolint:ireturn // Each step has its own type.
func (f *flow) Next(ctx context.Context) (signin.Step, error) {
	f.mu.Lock()

	client, token, shown, issued := f.client, f.token, f.shown, f.issued

	f.shown = true
	f.mu.Unlock()

	if client == nil {
		return nil, errFlowClosed
	}

	if !shown {
		return signin.Prompt{
			Listening: nil, Paste: nil, Code: "", URL: client.authorizeURL(token).Reveal(), Redirect: "",
			Expires: tokenLife,
		}, nil
	}

	ctx, cancel := context.WithDeadline(ctx, issued.Add(tokenLife))
	defer cancel()

	session, err := f.wait(ctx, client, token)
	if err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.client == nil {
		return nil, errFlowClosed
	}

	return signin.Done{Result: signin.Result{
		Secrets: map[string]secrets.Secret{
			itemLastfmKey: f.key, itemLastfmSecret: f.secret, itemLastfmSession: session.Key,
		},
		Extra: nil, Name: "", URL: "", User: session.User, Software: "", Summary: "", Albums: 0,
	}}, nil
}

// wait asks Last.fm whether the user allowed gofi at once, and then once every poll, until Last.fm
// hands out the session or ctx ends.
//
// Parameters:
//   - ctx: bounds the wait.
//   - client: calls Last.fm with the API account.
//   - token: the request token.
//
// Returns:
//   - apiSession: the account and its session key.
//   - error: the end of ctx, or a call failure other than the user not having allowed gofi yet.
func (f *flow) wait(ctx context.Context, client *apiClient, token string) (apiSession, error) {
	ticker := time.NewTicker(f.poll)
	defer ticker.Stop()

	for {
		session, err := client.session(ctx, token)

		switch {
		case err == nil:
			return session, nil
		case !errors.Is(err, ErrNotAllowed):
			return apiSession{}, fmt.Errorf("log in to Last.fm: %w", err)
		default:
			// The user has not allowed gofi yet.
		}

		select {
		case <-ctx.Done():
			return apiSession{}, fmt.Errorf("wait for Last.fm: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
