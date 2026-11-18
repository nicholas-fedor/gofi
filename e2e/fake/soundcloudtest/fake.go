// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Fake plays SoundCloud for one app and one account: its sign-in and API on one server, and the
// CDN its stream links redirect to on another. Through [Fake.Client], requests to SoundCloud's
// own hosts reach those servers, so the code under test names SoundCloud's addresses. With
// [Options.Direct], the fake names its servers' own addresses instead, for a gofi binary that
// reaches it through GOFI_E2E_SOUNDCLOUD.
type Fake struct {
	// api serves the sign-in and the API.
	api *httptest.Server
	// cdn serves the audio and the artwork.
	cdn *httptest.Server
	// transport carries the requests of [Fake.Client]. It keeps its idle connections apart from
	// [http.DefaultTransport]'s, which every httptest server closes as it shuts down.
	transport *http.Transport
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
	// leaks counts the CDN requests that carried an Authorization header.
	leaks int
	// mu guards every field but the servers.
	mu sync.Mutex
}

// Options say how a [Fake] answers.
type Options struct {
	// User is the account's username.
	User string
	// PageSize is the most entries a page of a listing holds, whatever limit the request asks for.
	// Paging then shows with few entries. 0 means the request's limit.
	PageSize int
	// ExpiresIn is how many seconds an access token lasts, or 0 for an hour.
	ExpiresIn int
	// Direct names the fake's servers' own addresses in its links, rather than SoundCloud's.
	Direct bool
	// Revoked makes the token endpoint refuse every refresh token.
	Revoked bool
	// MessageShape answers invalid_grant in SoundCloud's own shape, {"code": 400, "message":
	// "invalid_grant"}, rather than OAuth's, {"error": "invalid_grant"}.
	MessageShape bool
	// Deny makes the user refuse the sign-in.
	Deny bool
	// RateLimited answers every API request with HTTP 429.
	RateLimited bool
}

// grant is a sign-in code waiting to be traded.
type grant struct {
	// challenge is the S256 challenge the sign-in sent.
	challenge string
	// redirect is the redirect address the sign-in sent.
	redirect string
}

// roundTrip sends a request, as an [http.RoundTripper] does.
type roundTrip func(req *http.Request) (*http.Response, error)

// The fake's app, tokens and signatures. Tests look for each in errors, logs, output and run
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
	CodePrefix = "sc-code-"
	// Signature is the signature in every CDN link, as SoundCloud signs its media links.
	Signature = "fake-cdn-signature"
	// DefaultUser is the account's username when [Options.User] names none.
	DefaultUser = "nick"
)

// SoundCloud's hosts, which [Fake.Client] sends to the fake.
const (
	// apiHost serves the API.
	apiHost = "api.soundcloud.com"
	// signInHost serves the sign-in.
	signInHost = "secure.soundcloud.com"
	// cdnHost serves the media.
	cdnHost = "cf-media.sndcdn.com"
	// cdnSuffix ends every CDN host.
	cdnSuffix = ".sndcdn.com"
	// playbackSuffix ends the hosts of the AAC playlists.
	playbackSuffix = ".soundcloud.cloud"
)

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
		api: nil, cdn: nil, transport: nil, codes: map[string]grant{}, access: map[string]bool{}, refresh: "",
		calls: nil, cdnCalls: nil, opts: Options{}, issued: 0, refreshes: 0, leaks: 0, mu: sync.Mutex{},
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

	fake.transport = base.Clone()
	fake.api = httptest.NewServer(fake.apiHandler())
	fake.cdn = httptest.NewServer(fake.cdnHandler())

	// The cleanups run in reverse order, so the transport drops its idle connections after the
	// servers close.
	t.Cleanup(fake.transport.CloseIdleConnections)
	t.Cleanup(fake.api.Close)
	t.Cleanup(fake.cdn.Close)

	return fake
}

// APIURL returns the address of SoundCloud's API as the fake names it.
//
// Returns:
//   - string: the API server's address with [Options.Direct], or https://api.soundcloud.com.
func (f *Fake) APIURL() string {
	if f.direct() {
		return f.api.URL
	}

	return "https://" + apiHost
}

// AuthorizeURL returns the address of SoundCloud's sign-in page as the fake names it.
//
// Returns:
//   - string: such as https://secure.soundcloud.com/authorize.
func (f *Fake) AuthorizeURL() string {
	return f.signInBase() + "/authorize"
}

// CDNCalls returns the CDN's requests so far, as method and path.
//
// Returns:
//   - []string: the requests, in order.
func (f *Fake) CDNCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.cdnCalls...)
}

// Calls returns the API's requests so far, as method and path, such as GET /me/likes/tracks.
//
// Returns:
//   - []string: the requests, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// Change changes how the fake answers from now on.
//
// Parameters:
//   - change: the change to the options.
func (f *Fake) Change(change func(opts *Options)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	change(&f.opts)
}

// Client returns an HTTP client that sends requests to SoundCloud's hosts to the fake over plain
// http. It sends any other request as it is.
//
// Returns:
//   - *[http.Client]: the client.
func (f *Fake) Client() *http.Client {
	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		target := f.route(req.URL.Hostname())
		if target == nil {
			return f.transport.RoundTrip(req)
		}

		sent := req.Clone(req.Context())

		sent.URL.Scheme, sent.URL.Host = target.Scheme, target.Host

		resp, err := f.transport.RoundTrip(sent)
		if err != nil {
			return nil, err //nolint:wrapcheck // The fake's own transport failure.
		}

		// The response answers the request to SoundCloud's host, so the addresses a playlist
		// names relative to it stay on that host.
		resp.Request = req

		return resp, nil
	})}
}

// DropAccess makes the API refuse every access token handed out so far, as one that expired
// early.
func (f *Fake) DropAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.access = map[string]bool{}
}

// Issue signs the account in without the browser, as a sign-in that finished earlier did.
//
// Returns:
//   - string: the refresh token, the only one the token endpoint accepts now.
func (f *Fake) Issue() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, refresh := f.mint()

	return refresh
}

// Leaks returns how many CDN requests carried an Authorization header, which none may.
//
// Returns:
//   - int: the count.
func (f *Fake) Leaks() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.leaks
}

// Refresh returns the refresh token the token endpoint accepts now.
//
// Returns:
//   - string: the token, or "" before any sign-in.
func (f *Fake) Refresh() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.refresh
}

// Refreshes returns how many renewals the token endpoint answered with new tokens.
//
// Returns:
//   - int: the count.
func (f *Fake) Refreshes() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.refreshes
}

// TokenURL returns the address of SoundCloud's token endpoint as the fake names it.
//
// Returns:
//   - string: such as https://secure.soundcloud.com/oauth/token.
func (f *Fake) TokenURL() string {
	return f.signInBase() + "/oauth/token"
}

// URL returns the address of the API server itself, which GOFI_E2E_SOUNDCLOUD names for a gofi
// binary.
//
// Returns:
//   - string: the address.
func (f *Fake) URL() string {
	return f.api.URL
}

// cdnURL returns the CDN's address as the fake's links name it.
//
// Returns:
//   - string: the CDN server's address with [Options.Direct], or https://cf-media.sndcdn.com.
func (f *Fake) cdnURL() string {
	if f.direct() {
		return f.cdn.URL
	}

	return "https://" + cdnHost
}

// direct reports whether the fake names its servers' own addresses.
//
// Returns:
//   - bool: whether [Options.Direct] is set.
func (f *Fake) direct() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.opts.Direct
}

// mint hands out a new access token and refresh token, and makes the refresh token the only
// one the token endpoint accepts. The caller holds the lock.
//
// Returns:
//   - string: the access token.
//   - string: the refresh token.
//
//nolint:nonamedreturns // Same-type returns need names.
func (f *Fake) mint() (access, refresh string) {
	f.issued++

	access = AccessPrefix + strconv.Itoa(f.issued)
	refresh = RefreshPrefix + strconv.Itoa(f.issued)

	f.access[access], f.refresh = true, refresh

	return access, refresh
}

// route returns the server a host stands for.
//
// Parameters:
//   - host: the request's host.
//
// Returns:
//   - *[url.URL]: the API or CDN server's address, or nil for a host that is not SoundCloud's.
func (f *Fake) route(host string) *url.URL {
	var server *httptest.Server

	switch {
	case host == apiHost, host == signInHost:
		server = f.api
	case strings.HasSuffix(host, cdnSuffix), strings.HasSuffix(host, playbackSuffix):
		server = f.cdn
	default:
		return nil
	}

	target, err := url.Parse(server.URL)
	if err != nil {
		return nil
	}

	return target
}

// signInBase returns the address the sign-in's pages live under.
//
// Returns:
//   - string: the API server's address with [Options.Direct], or https://secure.soundcloud.com.
func (f *Fake) signInBase() string {
	if f.direct() {
		return f.api.URL
	}

	return "https://" + signInHost
}

// RoundTrip sends the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the failure to send it.
func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
