// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// plexServer is a Plex Media Server. When the server refuses its token, it asks plex.tv for the
// server's current token with the account token and keeps it in the secrets store.
type plexServer struct {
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
	tv *plex.TV
	// http sends the requests.
	http *http.Client
	// stored is the server with the stored token, which is traded for a transient one.
	stored *plex.Server
	// server is the server with the token in use, a transient one once traded, or nil before.
	server *plex.Server
	// tokens holds one slot, taken while a call reads or changes stored, server, refreshedAt,
	// failure, failedAt and noTransient. A waiting caller can give up when its context ends.
	tokens chan struct{}
	// account is the account token, which lists the account's servers and their tokens.
	account secrets.Secret
	// key is the source key the server's artists, albums and tracks carry.
	key string
	// layout is where each music section's tracks start, built on first use.
	layout []plexSection
	// acct is the source.
	acct accounts.Account
	// mu guards layout.
	mu sync.Mutex
	// layoutMu makes one caller build the layout while the others wait for it.
	layoutMu sync.Mutex
	// noTransient records that the server will not issue transient tokens, so none is asked for
	// again and the stored token serves every request.
	noTransient bool
}

// Plex source details.
const (
	// KindPlex names Plex Media Servers.
	KindPlex = "plex"
	// FieldPlexToken is the credential field holding the server's access token.
	FieldPlexToken = FieldJellyfinToken
	// FieldPlexAccount is the credential field holding the account token.
	FieldPlexAccount = "account"
	// ExtraPlexClient is the extra detail holding gofi's client identifier.
	ExtraPlexClient = "clientId"
	// ExtraPlexMachine is the extra detail holding the server's machine identifier.
	ExtraPlexMachine = "machineId"
	// ExtraPlexTV overrides the plex.tv address, for tests.
	ExtraPlexTV = "plexTv"
	// refreshCooldown is how soon after a renewal another one reuses it, so parallel syncs that
	// all see an expired token renew it once. plex.tv rate-limits renewals.
	refreshCooldown = 30 * time.Second
	// listTimeout bounds one track listing. A large library's first listing can take tens of
	// seconds while the server builds it.
	listTimeout = 2 * time.Minute
)

// ErrSignedOut is returned when plex.tv no longer accepts gofi's sign-in, such as after the
// user removed gofi from the account's authorized devices. It matches [ErrSignIn].
var ErrSignedOut = fmt.Errorf(
	"%w: the Plex sign-in was revoked (run gofi source remove, then gofi source add plex)", ErrSignIn,
)

var (
	_ Server          = (*plexServer)(nil)
	_ plex.Connector  = (*plexServer)(nil)
	_ search.Searcher = (*plexServer)(nil)
)

// newPlexServer builds a Plex server from an account's tokens, key and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - creds: the secrets store, which keeps renewed tokens.
//   - client: the HTTP client.
//
// Returns:
//   - *plexServer: the server.
//   - error: [ErrMissingDetails], or a bad address.
func newPlexServer(
	acct *accounts.Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (*plexServer, error) {
	clientID, machineID := acct.Extra[ExtraPlexClient], acct.Extra[ExtraPlexMachine]
	if fields[FieldPlexToken].Empty() || fields[FieldPlexAccount].Empty() || clientID == "" || machineID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, ErrMissingDetails)
	}

	tvURL := acct.Extra[ExtraPlexTV]
	if tvURL == "" {
		tvURL = plex.DefaultTV
	}

	tv, err := plex.NewTV(client, tvURL, clientID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	pms, err := plex.NewServer(client, acct.URL, clientID, fields[FieldPlexToken])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &plexServer{
		tv: tv, account: fields[FieldPlexAccount], creds: creds, http: client, stored: pms, server: nil,
		acct: *acct, key: Key(acct), layout: nil,
		refreshedAt: time.Time{}, failedAt: time.Time{}, failure: nil, tokens: make(chan struct{}, 1),
		mu: sync.Mutex{}, layoutMu: sync.Mutex{}, noTransient: false,
	}, nil
}

// Current returns the server with the token in use, trading the stored token for a transient
// one first, so the server does not ask plex.tv about every request.
//
// Parameters:
//   - ctx: bounds the trade.
//
// Returns:
//   - *plex.Server: the server.
//   - error: [ErrSignedOut] once gofi's sign-in was revoked, the context's end while waiting for
//     another call's renewal, or the trade failure other than an expired stored token, which
//     Refresh handles.
func (s *plexServer) Current(ctx context.Context) (*plex.Server, error) {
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
	case errors.Is(err, plex.ErrExpired):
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
func (s *plexServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := plex.WithRefresh(ctx, s, func(server *plex.Server) (string, error) {
		machine, _, identityErr := server.Identity(ctx)
		if identityErr != nil {
			return "", fmt.Errorf("check server: %w", identityErr)
		}

		return machine, nil
	})
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return KindPlex, nil
}

// Refresh gets a working token after the server refused the one in use: a new transient token
// when the stored one still works, or else the server's current token from plex.tv.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *plex.Server: the server with a working token.
//   - error: [ErrSignedOut] when gofi's sign-in was revoked, the last failure again during the
//     cooldown, the context's end while waiting for another call's renewal, or the failure.
func (s *plexServer) Refresh(ctx context.Context) (*plex.Server, error) {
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

// Scan reports when the music libraries last changed, from their scan and change times.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - ScanState: the state.
//   - error: the call failure.
func (s *plexServer) Scan(ctx context.Context) (ScanState, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	sections, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Section, error) {
		return server.MusicSections(ctx)
	})
	if err != nil {
		return ScanState{}, err //nolint:wrapcheck // The caller names the source.
	}

	stamps := make([]string, 0, len(sections))
	scanning := false

	for _, section := range sections {
		stamps = append(stamps, section.Key+":"+strconv.FormatInt(max(section.ScannedAt, section.ContentChangedAt), 10))
		scanning = scanning || bool(section.Refreshing)
	}

	return ScanState{LastScan: strings.Join(stamps, ","), Scanning: scanning}, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *plexServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
	return plex.NewSource(s)
}
