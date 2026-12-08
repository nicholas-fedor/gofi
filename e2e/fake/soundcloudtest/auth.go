// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// grant is a sign-in code waiting to be traded.
type grant struct {
	// challenge is the S256 challenge the sign-in sent.
	challenge string
	// redirect is the redirect address the sign-in sent.
	redirect string
}

// The answers of the sign-in.
const (
	// errInvalidGrant is a code or refresh token the token endpoint refuses.
	errInvalidGrant = "invalid_grant"
	// errInvalidClient is an app the fake does not know.
	errInvalidClient = "invalid_client"
	// defaultExpiry is how many seconds an access token lasts by default.
	defaultExpiry = 3600
	// docsLink is the link in SoundCloud's error answers.
	docsLink = "https://developers.soundcloud.com"
)

// DropAccess makes the API refuse every access token handed out so far, as it refuses one that
// expired before its stated time.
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

	_, refresh := f.newTokens()

	return refresh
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

// authorize plays the page where the user lets the app in. It checks the app, the PKCE challenge
// and the redirect address. It sends the browser to the redirect address with a fresh code and
// the state, or with access_denied when the user refuses.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) authorize(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	redirect, err := url.Parse(query.Get("redirect_uri"))

	switch {
	case query.Get("client_id") != ClientID:
		http.Error(resp, "unknown client", http.StatusBadRequest)

		return
	case err != nil || redirect.Scheme != "http" || redirect.Hostname() != "127.0.0.1":
		http.Error(resp, "the redirect address is not registered", http.StatusBadRequest)

		return
	case query.Get("response_type") != "code", query.Get("code_challenge_method") != "S256",
		query.Get("code_challenge") == "", query.Get("state") == "":
		http.Error(resp, "a PKCE sign-in is needed", http.StatusBadRequest)

		return
	default:
	}

	back := url.Values{"state": {query.Get("state")}}

	f.mu.Lock()

	if f.opts.Deny {
		back.Set("error", "access_denied")
	} else {
		f.issued++

		code := CodePrefix + strconv.Itoa(f.issued)

		f.codes[code] = grant{challenge: query.Get("code_challenge"), redirect: redirect.String()}

		back.Set("code", code)
	}

	f.mu.Unlock()

	redirect.RawQuery = back.Encode()

	//nolint:gosec // The redirect is the loopback address the sign-in names, as SoundCloud checks it.
	http.Redirect(resp, req, redirect.String(), http.StatusFound)
}

// token plays the token endpoint. It trades a code once, for the verifier whose challenge the
// sign-in sent and the same redirect address. It spends a refresh token once. It answers each
// with a new access token and a new refresh token.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) token(resp http.ResponseWriter, req *http.Request) {
	err := req.ParseForm()
	if err != nil || req.PostForm.Get("client_id") != ClientID || req.PostForm.Get("client_secret") != ClientSecret {
		f.oauthError(resp, http.StatusUnauthorized, errInvalidClient)

		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	switch req.PostForm.Get("grant_type") {
	case "authorization_code":
		f.trade(resp, req.PostForm)
	case "refresh_token":
		f.renew(resp, req.PostForm)
	default:
		f.oauthError(resp, http.StatusBadRequest, "unsupported_grant_type")
	}
}

// trade answers a code's grant. The caller holds the lock.
//
// Parameters:
//   - resp: the response.
//   - form: the grant.
func (f *Fake) trade(resp http.ResponseWriter, form url.Values) {
	code := form.Get("code")
	waiting, ok := f.codes[code]

	delete(f.codes, code)

	sum := sha256.Sum256([]byte(form.Get("code_verifier")))

	switch {
	case !ok, base64.RawURLEncoding.EncodeToString(sum[:]) != waiting.challenge:
		f.oauthError(resp, http.StatusBadRequest, errInvalidGrant)
	case form.Get("redirect_uri") != waiting.redirect:
		f.oauthError(resp, http.StatusBadRequest, errInvalidGrant)
	default:
		f.tokens(resp)
	}
}

// renew answers a refresh token's grant: the token works once, and only while it is the one the
// fake handed out last. The caller holds the lock.
//
// Parameters:
//   - resp: the response.
//   - form: the grant.
func (f *Fake) renew(resp http.ResponseWriter, form url.Values) {
	sent := form.Get("refresh_token")

	if f.opts.Revoked || sent == "" || sent != f.refresh {
		f.oauthError(resp, http.StatusBadRequest, errInvalidGrant)

		return
	}

	f.refreshes++

	f.tokens(resp)
}

// tokens answers a grant with a new access token and a new refresh token. The caller holds the
// lock.
//
// Parameters:
//   - resp: the response.
func (f *Fake) tokens(resp http.ResponseWriter) {
	access, refresh := f.newTokens()

	expires := f.opts.ExpiresIn
	if expires <= 0 {
		expires = defaultExpiry
	}

	reply(resp, http.StatusOK, map[string]any{
		"access_token": access, "refresh_token": refresh, "expires_in": expires, "scope": "", "token_type": "bearer",
	})
}

// newTokens hands out a new access token and refresh token, and makes the refresh token the only
// one the token endpoint accepts.
//
// The caller holds the lock.
//
// Returns:
//   - string: the access token.
//   - string: the refresh token.
//
//nolint:nonamedreturns // Same-type returns need names.
func (f *Fake) newTokens() (access, refresh string) {
	f.issued++

	access = AccessPrefix + strconv.Itoa(f.issued)
	refresh = RefreshPrefix + strconv.Itoa(f.issued)

	f.access[access], f.refresh = true, refresh

	return access, refresh
}

// oauthError answers with an OAuth error, in the format [Options.MessageShape] chooses. The
// caller may hold the lock, because the option is read without it.
//
// Parameters:
//   - resp: the response.
//   - status: the HTTP status.
//   - code: the error code.
func (f *Fake) oauthError(resp http.ResponseWriter, status int, code string) {
	if f.opts.MessageShape {
		reply(resp, status, map[string]any{"code": status, "message": code, "link": docsLink})

		return
	}

	reply(resp, status, map[string]string{"error": code})
}

// authorized checks a request's access token, and records the call. The caller does not hold
// the lock.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - int: 0 for a token the API accepts, or the status to refuse the request with.
func (f *Fake) authorized(req *http.Request) int {
	header := req.Header.Get("Authorization")
	token, ok := strings.CutPrefix(header, "OAuth ")

	if !ok {
		token, ok = strings.CutPrefix(header, "Bearer ")
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, req.Method+" "+req.URL.Path)

	switch {
	case f.opts.RateLimited:
		return http.StatusTooManyRequests
	case !ok || !f.access[token]:
		return http.StatusUnauthorized
	default:
		return 0
	}
}

// reply writes a JSON answer.
//
// Parameters:
//   - resp: the response.
//   - status: the HTTP status.
//   - body: what to encode.
func reply(resp http.ResponseWriter, status int, body any) {
	resp.Header().Set("Content-Type", "application/json; charset=utf-8")
	resp.WriteHeader(status)

	_ = json.NewEncoder(resp).Encode(body) //nolint:errcheck,errchkjson // A test server's answer.
}

// apiError answers an API request with SoundCloud's error shape.
//
// Parameters:
//   - resp: the response.
//   - status: the HTTP status.
func apiError(resp http.ResponseWriter, status int) {
	reply(resp, status, map[string]any{
		"code": status, "message": http.StatusText(status), "link": docsLink,
	})
}

// Approve opens a sign-in's link as the browser does, without following the redirect, and
// returns the address the browser would end on, as a user who approves the sign-in sees it.
//
// Parameters:
//   - tb: the test, failed when the sign-in page does not send the browser back.
//   - signIn: the sign-in's link.
//
// Returns:
//   - string: the redirect address with the code and the state.
func (f *Fake) Approve(tb testing.TB, signIn string) string {
	tb.Helper()

	browser := &http.Client{
		Transport:     f.Client().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Jar:           nil,
		Timeout:       0,
	}

	req, err := http.NewRequestWithContext(tb.Context(), http.MethodGet, signIn, http.NoBody)
	if err != nil {
		tb.Fatalf("open the sign-in: %v", err)
	}

	resp, err := browser.Do(req)
	if err != nil {
		tb.Fatalf("open the sign-in: %v", err)
	}

	defer func() { _ = resp.Body.Close() }()

	location := resp.Header.Get("Location")
	if location == "" {
		tb.Fatal("the sign-in page did not send the browser back")
	}

	return location
}
