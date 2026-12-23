// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

// Fake is a Last.fm API that knows one API account and one user.
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// account holds the API account, the user, and the user's session key.
	account Account
	// tokens maps each request token handed out to whether the user allowed it.
	tokens map[string]bool
	// playing holds the now playing reports, in order.
	playing []Scrobble
	// scrobbles holds the accepted scrobbles, in order.
	scrobbles []Scrobble
	// failures holds the error codes the next track calls answer with, in order.
	failures []int
	// ignores holds the ignored codes the next scrobbles get, in order.
	ignores []int
	// batches holds how many scrobbles each scrobble call sent, in order.
	batches []int
	// sessions counts the sessions handed out.
	sessions int
	// mu guards every field but server and account.
	mu sync.Mutex
	// allowAll allows every request token as it is handed out.
	allowAll bool
}

// Account is the API account the fake knows and the user it signs in.
type Account struct {
	// Key is the API key.
	Key string
	// Secret is the shared secret.
	Secret string
	// User is the user's name.
	User string
	// Session is the session key a sign-in hands out.
	Session string
}

// Scrobble is one play the fake heard of.
type Scrobble struct {
	// Artist is the artist as gofi sent it.
	Artist string
	// Track is the track title.
	Track string
	// Album is the album, or "".
	Album string
	// Timestamp is when the play started, in Unix seconds, or "" for now playing.
	Timestamp string
	// Duration is the track's length in seconds, or "".
	Duration string
}

// Ignored codes a scrobble can come back with, for [Fake.Ignore].
const (
	// IgnoredTooOld means the play is older than Last.fm accepts.
	IgnoredTooOld = 3
	// IgnoredDailyLimit means the account reached its daily scrobble limit.
	IgnoredDailyLimit = 5
)

// The API account and the user a fake Last.fm knows, distinctive so the leak checks can look for
// them.
const (
	// Key is the API key, which is in the address of the authorization page.
	Key = "e2e-lastfm-api-key-5c1d"
	// Secret is the shared secret that signs every call.
	Secret = "e2e-lastfm-shared-secret-9e2b"
	// Session is the session key a sign-in hands out.
	Session = "e2e-lastfm-session-key-07aa"
	// TokenPrefix starts every token a sign-in begins with, which is in the address of the
	// authorization page.
	TokenPrefix = "e2e-lastfm-token-"
	// User is the user's name.
	User = "nick"
)

// Credentials returns the credentials the fake accepts or hands out, which gofi must keep secret. A
// token with a number is listed by its prefix.
//
// Returns:
//   - []string: the credentials.
func Credentials() []string {
	return []string{Key, Secret, Session, TokenPrefix}
}

// E2EAccount returns what a fake Last.fm for the end-to-end tests knows, for [New].
//
// Returns:
//   - Account: the API account, the user, and the session key.
func E2EAccount() Account {
	return Account{Key: Key, Secret: Secret, User: User, Session: Session}
}

// New starts a fake that knows account, closed when the test ends.
//
// Parameters:
//   - tb: the test.
//   - account: the API account, the user, and the session key.
//
// Returns:
//   - *Fake: the fake.
func New(tb testing.TB, account Account) *Fake {
	tb.Helper()

	fake := &Fake{
		server: nil, account: account, tokens: map[string]bool{}, playing: nil, scrobbles: nil, failures: nil,
		ignores: nil, batches: nil, sessions: 0, mu: sync.Mutex{}, allowAll: false,
	}

	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	tb.Cleanup(fake.server.Close)

	return fake
}

// Allow allows every request token handed out so far.
func (f *Fake) Allow() {
	f.mu.Lock()
	defer f.mu.Unlock()

	for token := range f.tokens {
		f.tokens[token] = true
	}
}

// AllowAll allows every request token handed out so far and every one handed out later. A sign-in
// that gets every answer at once, such as one through a command line fed from a pipe, then
// finishes.
func (f *Fake) AllowAll() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.allowAll = true

	for token := range f.tokens {
		f.tokens[token] = true
	}
}

// Batches returns how many scrobbles each scrobble call sent so far, in order.
//
// Returns:
//   - []int: the batch sizes.
func (f *Fake) Batches() []int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]int(nil), f.batches...)
}

// Client returns an HTTP client that hands each request straight to the fake, in memory. Tests in a
// synctest bubble use it, because time there stands still while a goroutine waits on a network
// connection.
//
// Returns:
//   - *[http.Client]: the client.
func (f *Fake) Client() *http.Client {
	return &http.Client{Transport: httpxtest.Transport{Handler: http.HandlerFunc(f.serve)}}
}

// Fail makes the next track calls answer with the Last.fm error codes, one each, in order.
//
// Parameters:
//   - codes: the error codes, such as 11 for the service offline.
func (f *Fake) Fail(codes ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failures = append(f.failures, codes...)
}

// Ignore makes the next scrobbles come back ignored with the codes, one each, in order, where 0
// accepts the scrobble.
//
// Parameters:
//   - codes: the ignored codes, such as [IgnoredTooOld].
func (f *Fake) Ignore(codes ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.ignores = append(f.ignores, codes...)
}

// Playing returns the now playing reports so far, in order.
//
// Returns:
//   - []Scrobble: the reports.
func (f *Fake) Playing() []Scrobble {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]Scrobble(nil), f.playing...)
}

// Scrobbles returns the accepted scrobbles so far, in order.
//
// Returns:
//   - []Scrobble: the scrobbles.
func (f *Fake) Scrobbles() []Scrobble {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]Scrobble(nil), f.scrobbles...)
}

// Sessions returns how many sessions the fake handed out so far, one for each sign-in a client
// finished once the user allowed it.
//
// Returns:
//   - int: the count.
func (f *Fake) Sessions() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.sessions
}

// URL returns the fake's API root.
//
// Returns:
//   - string: the address.
func (f *Fake) URL() string {
	return f.server.URL + "/2.0/"
}
