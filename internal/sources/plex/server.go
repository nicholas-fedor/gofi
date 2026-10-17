// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// server is a Plex Media Server. When the server refuses its token, it asks plex.tv for the
// server's current token with the account token and keeps it in the secrets store.
type server struct {
	// refreshedAt is when the server token was last renewed, or the zero time.
	refreshedAt time.Time
	// failedAt is when the last renewal failed, or the zero time.
	failedAt time.Time
	// failure is the last renewal's failure, or nil. Refresh reports it again during the cooldown,
	// and for good once gofi's sign-in is revoked.
	failure error
	// creds keeps renewed tokens.
	creds secrets.Store
	// tv finds the server's current token.
	tv *TV
	// http sends the requests.
	http *http.Client
	// stored is the server with the stored token, which is traded for a transient one.
	stored *MediaServer
	// server is the server with the token in use, a transient one once traded, or nil before.
	server *MediaServer
	// tokens holds one slot, taken while a call reads or changes stored, server, refreshedAt,
	// failure, failedAt and noTransient. A waiting caller can give up when its context ends.
	tokens chan struct{}
	// ratingKeys maps the part keys of the tracks reported to their rating keys, so each track is
	// looked up once.
	ratingKeys map[string]string
	// playlistArt maps the rating key of each listed playlist with an image to the image's
	// server path, so [server.Art] fetches a playlist's image by its Ref.
	playlistArt map[string]string
	// account is the account token, which lists the account's servers and their tokens.
	account secrets.Secret
	// key is the source key the server's artists, albums and tracks carry.
	key string
	// acct is the source.
	acct accounts.Account
	// mu guards ratingKeys and playlistArt.
	mu sync.Mutex
	// noTransient records that the server will not issue transient tokens, so none is asked for
	// again and the stored token serves every request.
	noTransient bool
}

// Plex source details.
const (
	// FieldToken is the credential field holding the server's access token.
	FieldToken = "token"
	// FieldAccount is the credential field holding the account token.
	FieldAccount = "account"
	// ExtraClient is the extra detail holding gofi's client identifier.
	ExtraClient = "clientId"
	// ExtraMachine is the extra detail holding the server's machine identifier.
	ExtraMachine = "machineId"
	// ExtraTV overrides the plex.tv address, for tests.
	ExtraTV = "plexTv"
	// refreshCooldown is how soon after a renewal another one reuses it, so parallel calls that
	// all see an expired token renew it once. plex.tv rate-limits renewals.
	refreshCooldown = 30 * time.Second
	// listTimeout bounds one album listing. A large library's first sorted listing can take tens
	// of seconds while the server builds it.
	listTimeout = 2 * time.Minute
)

// ErrSignedOut is returned when plex.tv no longer accepts gofi's sign-in, such as after the
// user removed gofi from the account's authorized devices. It matches [sources.ErrSignIn].
var ErrSignedOut = fmt.Errorf("%w: signed out of plex.tv", sources.ErrSignIn)

var (
	_ accounts.Opener         = Open
	_ sources.Server          = (*server)(nil)
	_ Connector               = (*server)(nil)
	_ search.Searcher         = (*server)(nil)
	_ sources.ArtistBrowser   = (*server)(nil)
	_ sources.TrackBrowser    = (*server)(nil)
	_ sources.PlaylistBrowser = (*server)(nil)
)

// Open builds a Plex server from an account's credential fields, without contacting it. It
// is the [accounts.Opener] for [accounts.KindPlex].
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - creds: the secrets store, which keeps renewed tokens.
//   - client: the HTTP client.
//
// Returns:
//   - sources.Server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad address.
//
//nolint:ireturn // Open is an accounts.Opener, which returns the sources.Server contract.
func Open(
	acct *accounts.Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (sources.Server, error) {
	server, err := newServer(acct, fields, creds, client)
	if err != nil {
		return nil, err
	}

	return server, nil
}

// newServer builds a Plex server from an account's tokens, key and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - creds: the secrets store, which keeps renewed tokens.
//   - client: the HTTP client.
//
// Returns:
//   - *server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad address.
func newServer(
	acct *accounts.Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (*server, error) {
	clientID, machineID := acct.Extra[ExtraClient], acct.Extra[ExtraMachine]
	if fields[FieldToken].Empty() || fields[FieldAccount].Empty() || clientID == "" || machineID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, accounts.ErrMissingDetails)
	}

	tvURL := acct.Extra[ExtraTV]
	if tvURL == "" {
		tvURL = TVBase()
	}

	tv, err := NewTV(client, tvURL, clientID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	pms, err := NewMediaServer(client, acct.URL, clientID, fields[FieldToken])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &server{
		tv: tv, account: fields[FieldAccount], creds: creds, http: client, stored: pms, server: nil,
		acct: *acct, key: acct.Key(), refreshedAt: time.Time{}, failedAt: time.Time{}, failure: nil,
		tokens: make(chan struct{}, 1), noTransient: false, ratingKeys: make(map[string]string),
		playlistArt: make(map[string]string), mu: sync.Mutex{},
	}, nil
}

// Current returns the server with the token in use, trading the stored token for a transient
// one first, so the server does not ask plex.tv about every request.
//
// Parameters:
//   - ctx: bounds the trade.
//
// Returns:
//   - *MediaServer: the server.
//   - error: [ErrSignedOut] once gofi's sign-in was revoked, the context's end while waiting for
//     another call's renewal, or the trade failure other than an expired stored token, which
//     Refresh handles.
func (s *server) Current(ctx context.Context) (*MediaServer, error) {
	err := s.lock(ctx)
	if err != nil {
		return nil, err
	}

	defer s.unlock()

	if errors.Is(s.failure, ErrSignedOut) {
		return nil, s.failure
	}

	if s.server != nil {
		return s.server, nil
	}

	transient, err := s.trade(ctx, s.stored)

	switch {
	case errors.Is(err, ErrExpired):
		// The stored token is refused. Using it makes the call fail the same way, and WithRefresh
		// then renews it.
		return s.stored, nil
	case err != nil:
		return nil, err
	default:
		s.server = transient

		return transient, nil
	}
}

// Describe checks the server and its token.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: "plex".
//   - error: the call failure.
func (s *server) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := WithRefresh(ctx, s, func(server *MediaServer) (string, error) {
		machine, _, identityErr := server.Identity(ctx)
		if identityErr != nil {
			return "", fmt.Errorf("check server: %w", identityErr)
		}

		return machine, nil
	})
	if err != nil {
		return "", err
	}

	return accounts.KindPlex, nil
}

// Refresh gets a working token after the server refused the one in use: a new transient token
// when the stored one still works, or else the server's current token from plex.tv.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *MediaServer: the server with a working token.
//   - error: [ErrSignedOut] when gofi's sign-in was revoked, the last failure again during the
//     cooldown, the context's end while waiting for another call's renewal, or the failure.
func (s *server) Refresh(ctx context.Context) (*MediaServer, error) {
	err := s.lock(ctx)
	if err != nil {
		return nil, err
	}

	defer s.unlock()

	if !s.refreshedAt.IsZero() && time.Since(s.refreshedAt) < refreshCooldown && s.server != nil {
		return s.server, nil
	}

	if s.failing() {
		return nil, s.failure
	}

	if transient, ok := s.retrade(ctx); ok {
		return transient, nil
	}

	pms, err := s.renew(ctx)
	if err != nil {
		s.failure, s.failedAt = err, time.Now()

		return nil, err
	}

	s.stored = pms

	transient, err := s.trade(ctx, pms)
	if err != nil {
		transient = pms
	}

	s.server, s.refreshedAt, s.failure = transient, time.Now(), nil

	return transient, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *server) Source() sources.Source { //nolint:ireturn // The sources.Server interface returns it.
	return NewSource(s)
}
