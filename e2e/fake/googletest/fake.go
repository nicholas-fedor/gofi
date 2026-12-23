// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package googletest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

// Fake plays Google's OAuth endpoints and the YouTube Data API for one OAuth client of the TVs and
// Limited Input devices type and one account.
//
// [Fake.Client] serves it every request in memory, whatever host the request names, so the code
// under test names Google's own addresses. It opens no socket, so it serves a test in a synctest
// bubble too. [Fake.URL] starts a server for a process that connects to the fake by address.
type Fake struct {
	// server is the HTTP server, or nil before [Fake.URL] starts it.
	server *httptest.Server
	// cleanup registers a function to run when the test that made the fake ends.
	cleanup func(func())
	// access is the access token the API accepts now, or "" before the first.
	access string
	// hosts are the hosts the requests named, in order.
	hosts []string
	// calls are the requests, as method and path, in order.
	calls []string
	// opts is how the fake answers.
	opts Options
	// issued counts the access tokens handed out.
	issued int
	// start starts the server once.
	start sync.Once
	// mu guards every field but server, cleanup, and start.
	mu sync.Mutex
}

// Options say how a [Fake] answers.
type Options struct {
	// Channel is the account's channel name, or "" for an account without a channel.
	Channel string
	// Gone lists the video IDs videos.list leaves out.
	Gone []string
	// Pending is how many checks of the sign-in stay pending before approval.
	Pending int
	// SlowDowns is how many checks of the sign-in are told to slow down first.
	SlowDowns int
	// Playlists is how many playlists the account made, PLfake0000 on.
	Playlists int
	// Items is how many videos each playlist holds, the first of which is private.
	Items int
	// Desktop makes the client one of the Desktop app type, which the device flow refuses.
	Desktop bool
	// Deny makes the user refuse the sign-in.
	Deny bool
	// Expire makes the code expire before the user approves it.
	Expire bool
	// NoLikedMusic leaves LM out of the playlists the API reads by ID.
	NoLikedMusic bool
	// Revoked makes Google refuse the refresh token.
	Revoked bool
	// Disabled makes the API answer as for a project without the YouTube Data API v3 enabled.
	Disabled bool
	// Quota makes the API answer as for a project over its quota for the day.
	Quota bool
}

// roundTrip sends a request.
type roundTrip func(req *http.Request) (*http.Response, error)

// The fake's credentials and codes. The tests look for each in errors and logs, which must never
// hold one.
const (
	// ClientID is the OAuth client ID the fake knows.
	ClientID = "123-fake.apps.googleusercontent.com"
	// ClientSecret is the client's secret.
	ClientSecret = "GOCSPX-fake-client-secret"
	// UserCode is the code the user enters.
	UserCode = "GQVQ-JKEC"
	// DeviceCode is what gofi polls for the approval with.
	DeviceCode = "AH-fake-device-code"
	// RefreshToken is the refresh token the sign-in gives.
	RefreshToken = "1//fake-refresh-token"
	// AccessPrefix starts every access token the fake hands out.
	AccessPrefix = "ya29.fake-access-"
	// scope is the only scope the fake accepts.
	scope = "https://www.googleapis.com/auth/youtube.readonly"
	// DevicePage is the page the fake names for the code.
	DevicePage = "https://www.google.com/device"
	// LikedMusic is the ID of the Liked Music playlist.
	LikedMusic = "LM"
	// LikedVideos is the ID of the Liked Videos playlist.
	LikedVideos = "LL"
	// codeLife is how many seconds each of the fake's codes is valid.
	codeLife = 1800
	// tokenLife is how many seconds the fake's access tokens last.
	tokenLife = 3599
	// pollInterval is the wait between checks, in seconds, that the fake sets for a sign-in. It is
	// short because the sign-ins of the end-to-end tests wait in real time.
	pollInterval = 1
)

// Credentials returns the credentials the fake accepts or hands out, which gofi must keep secret. A
// token with a number is listed by its prefix.
//
// Returns:
//   - []string: the credentials.
func Credentials() []string {
	return []string{ClientSecret, DeviceCode, RefreshToken, AccessPrefix}
}

// New returns a fake that answers as opts say. A server [Fake.URL] starts closes when the test
// ends.
//
// Parameters:
//   - t: the test.
//   - opts: how the fake answers.
//
// Returns:
//   - *Fake: the fake.
func New(t *testing.T, opts *Options) *Fake {
	t.Helper()

	return &Fake{
		server: nil, cleanup: t.Cleanup, access: "", hosts: nil, calls: nil, opts: *opts, issued: 0,
		start: sync.Once{}, mu: sync.Mutex{},
	}
}

// Calls returns the requests so far, as method and path, such as GET /youtube/v3/playlists.
//
// Returns:
//   - []string: the requests, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.calls)
}

// Change edits the fake's options, which apply from the next request on. A test revokes the sign-in
// this way.
//
// Parameters:
//   - change: changes the options.
func (f *Fake) Change(change func(opts *Options)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	change(&f.opts)
}

// Client returns an HTTP client that serves every request in memory, whatever host it names. A
// request whose context ended fails as an ended request does.
//
// Returns:
//   - *[http.Client]: the client.
func (f *Fake) Client() *http.Client {
	served := httpxtest.Transport{Handler: http.HandlerFunc(f.serve)}

	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		err := req.Context().Err()
		if err != nil {
			if req.Body != nil {
				_ = req.Body.Close()
			}

			return nil, context.Cause(req.Context())
		}

		return served.RoundTrip(req)
	})}
}

// DropAccess makes the API refuse the access token it accepts now.
func (f *Fake) DropAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.access = "dropped"
}

// Hosts returns the hosts the requests named, in order.
//
// Returns:
//   - []string: the hosts, such as oauth2.googleapis.com.
func (f *Fake) Hosts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.hosts)
}

// Issued returns how many access tokens the fake handed out.
//
// Returns:
//   - int: the count.
func (f *Fake) Issued() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.issued
}

// URL returns the address of the fake's server, which starts on the first call. A process that
// connects to the fake by address needs it. A gofi built for the end-to-end tests is one, and it
// reads the address from GOFI_E2E_GOOGLE.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234.
func (f *Fake) URL() string {
	f.start.Do(func() {
		f.server = httptest.NewServer(http.HandlerFunc(f.serve))
		f.cleanup(f.server.Close)
	})

	return f.server.URL
}

// claim answers a check of the device sign-in.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, whose form holds the device code.
func (f *Fake) claim(resp http.ResponseWriter, req *http.Request) {
	switch {
	case req.PostFormValue("device_code") != DeviceCode:
		oauthError(resp, http.StatusBadRequest, "invalid_grant", "Malformed auth code.")
	case f.opts.SlowDowns > 0:
		f.opts.SlowDowns--

		oauthError(resp, http.StatusForbidden, "slow_down", "Forbidden")
	case f.opts.Deny:
		oauthError(resp, http.StatusForbidden, "access_denied", "Forbidden")
	case f.opts.Expire:
		oauthError(resp, http.StatusBadRequest, "expired_token", "Expired")
	case f.opts.Pending > 0:
		f.opts.Pending--

		oauthError(resp, http.StatusPreconditionRequired, "authorization_pending", "Precondition Required")
	default:
		reply(resp, http.StatusOK, map[string]any{
			"access_token": f.issue(), "expires_in": tokenLife, "refresh_token": RefreshToken, "scope": scope,
			"token_type": "Bearer",
		})
	}
}

// device starts a device sign-in.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, whose form holds the client ID and the scope.
func (f *Fake) device(resp http.ResponseWriter, req *http.Request) {
	switch {
	case req.PostFormValue("client_id") != ClientID:
		oauthError(resp, http.StatusUnauthorized, "invalid_client", "The OAuth client was not found.")
	case f.opts.Desktop:
		oauthError(resp, http.StatusUnauthorized, "invalid_client", "Invalid client type.")
	case req.PostFormValue("scope") != scope:
		oauthError(resp, http.StatusBadRequest, "invalid_scope", "Some requested scopes were invalid.")
	default:
		reply(resp, http.StatusOK, map[string]any{
			"device_code": DeviceCode, "user_code": UserCode, "verification_url": DevicePage,
			"expires_in": codeLife, "interval": pollInterval,
		})
	}
}

// issue hands out a new access token, which the API accepts from now on.
//
// Returns:
//   - string: the token.
func (f *Fake) issue() string {
	f.issued++

	f.access = fmt.Sprintf("%s%d", AccessPrefix, f.issued)

	return f.access
}

// serve answers one request.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, which is recorded.
func (f *Fake) serve(resp http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.hosts = append(f.hosts, req.URL.Host)
	f.calls = append(f.calls, req.Method+" "+req.URL.Path)

	switch req.URL.Path {
	case "/device/code":
		f.device(resp, req)
	case "/token":
		f.token(resp, req)
	default:
		f.api(resp, req)
	}
}

// token answers a check of the sign-in, or a renewal.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, whose form holds the client and the grant.
func (f *Fake) token(resp http.ResponseWriter, req *http.Request) {
	if req.PostFormValue("client_id") != ClientID || req.PostFormValue("client_secret") != ClientSecret {
		oauthError(resp, http.StatusUnauthorized, "invalid_client", "Unauthorized")

		return
	}

	switch req.PostFormValue("grant_type") {
	case "urn:ietf:params:oauth:grant-type:device_code":
		f.claim(resp, req)
	case "refresh_token":
		if f.opts.Revoked || req.PostFormValue("refresh_token") != RefreshToken {
			oauthError(resp, http.StatusBadRequest, "invalid_grant", "Token has been expired or revoked.")

			return
		}

		reply(resp, http.StatusOK, map[string]any{
			"access_token": f.issue(), "expires_in": tokenLife, "scope": scope, "token_type": "Bearer",
		})
	default:
		oauthError(resp, http.StatusBadRequest, "unsupported_grant_type", "Invalid grant_type.")
	}
}

// RoundTrip sends the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the failure.
func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// oauthError answers with an OAuth error.
//
// Parameters:
//   - resp: the response.
//   - status: the HTTP status.
//   - code: the error code.
//   - description: its description.
func oauthError(resp http.ResponseWriter, status int, code, description string) {
	reply(resp, status, map[string]string{"error": code, "error_description": description})
}

// reply answers with JSON.
//
// Parameters:
//   - resp: the response.
//   - status: the HTTP status.
//   - body: what to encode.
func reply(resp http.ResponseWriter, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "application/json")
	resp.WriteHeader(status)

	_, _ = resp.Write(data) //nolint:errcheck // The client side of the test reports a failed write.
}
