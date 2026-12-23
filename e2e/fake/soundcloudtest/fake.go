// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Fake plays SoundCloud for one app and one account. Its sign-in and API are on one server, and the
// CDN its stream links redirect to is on another.
//
// [Fake.Client] sends requests for SoundCloud's own hosts to those servers, so the code under test
// can use SoundCloud's addresses. With [Options.Direct], the fake's links have its servers' own
// addresses instead, for a gofi binary that connects to it through GOFI_E2E_SOUNDCLOUD.
type Fake struct {
	// servers are the API and CDN servers, and the transport [Fake.Client] reaches them through.
	servers *router
	// codes are the sign-in codes not yet traded, by code.
	codes map[string]grant
	// access holds the access tokens the API accepts.
	access map[string]bool
	// refresh is the refresh token the token endpoint accepts now, or "".
	refresh string
	// calls are the API's requests, as method and path, in order.
	calls []string
	// cdnCalls are the CDN's requests, as method and path, in order.
	cdnCalls []string
	// opts is how the fake answers.
	opts Options
	// issued counts the token pairs handed out.
	issued int
	// refreshes counts the renewals answered.
	refreshes int
	// leaks counts the CDN requests that had an Authorization header.
	leaks int
	// mu guards every field but servers.
	mu sync.Mutex
}

// Options say how a [Fake] answers.
type Options struct {
	// User is the account's username.
	User string
	// PageSize is the most entries a page of a listing has, whatever limit the request sets, or 0
	// for the request's limit. A small size makes a listing of few entries span pages.
	PageSize int
	// ExpiresIn is how many seconds an access token lasts, or 0 for an hour.
	ExpiresIn int
	// Direct names the fake's servers' own addresses in its links, rather than SoundCloud's.
	Direct bool
	// Revoked makes the token endpoint refuse every refresh token.
	Revoked bool
	// MessageShape answers invalid_grant in SoundCloud's own shape, `{"code": 400, "message":
	// "invalid_grant"}`, rather than OAuth's, `{"error": "invalid_grant"}`.
	MessageShape bool
	// Deny makes the user refuse the sign-in.
	Deny bool
	// RateLimited answers every API request with HTTP 429.
	RateLimited bool
}

// The fake's app, tokens, and signatures. Tests look for each in errors, logs, output, and run
// arguments, which must never hold one.
const (
	// ClientID is the app's client ID.
	ClientID = "fake-soundcloud-client-id"
	// ClientSecret is the app's client secret.
	ClientSecret = "fake-soundcloud-client-secret"
	// AccessPrefix starts every access token.
	AccessPrefix = "sc-access-"
	// RefreshPrefix starts every refresh token.
	RefreshPrefix = "sc-refresh-"
	// CodePrefix starts every sign-in code.
	CodePrefix = "sc-sign-in-code-"
	// Signature is the signature in every CDN link.
	Signature = "fake-cdn-signature"
	// DefaultUser is the account's username when [Options.User] names none.
	DefaultUser = "nick"
)

// Credentials returns the credentials the fake accepts or hands out, which gofi must keep secret. A
// token with a number is listed by its prefix.
//
// Returns:
//   - []string: the credentials.
func Credentials() []string {
	return []string{ClientSecret, AccessPrefix, RefreshPrefix, CodePrefix, Signature}
}

// New starts a fake, which closes when the test ends.
//
// Parameters:
//   - t: the test.
//   - opts: how it answers, or nil for the defaults.
//
// Returns:
//   - *Fake: the fake.
func New(t *testing.T, opts *Options) *Fake {
	t.Helper()

	fake := &Fake{
		servers: nil, codes: map[string]grant{}, access: map[string]bool{}, refresh: "", calls: nil, cdnCalls: nil,
		opts: Options{}, issued: 0, refreshes: 0, leaks: 0, mu: sync.Mutex{},
	}

	if opts != nil {
		fake.opts = *opts
	}

	if fake.opts.User == "" {
		fake.opts.User = DefaultUser
	}

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatalf("the default transport is a %T", http.DefaultTransport)
	}

	fake.servers = &router{
		transport: base.Clone(), api: httptest.NewServer(fake.apiHandler()), cdn: httptest.NewServer(fake.cdnHandler()),
	}

	// The cleanups run in reverse order. The servers close first, and the transport then drops
	// its idle connections.
	t.Cleanup(fake.servers.transport.CloseIdleConnections)
	t.Cleanup(fake.servers.api.Close)
	t.Cleanup(fake.servers.cdn.Close)

	return fake
}

// Change edits the fake's options, which apply from the next request on.
//
// Parameters:
//   - change: the change to the options.
func (f *Fake) Change(change func(opts *Options)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	change(&f.opts)
}
