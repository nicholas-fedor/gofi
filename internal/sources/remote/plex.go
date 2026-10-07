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
	// creds keeps renewed tokens.
	creds secrets.Store
	// tv finds the server's current token.
	tv *plex.TV
	// account is the account token, which lists the account's servers and their tokens.
	account secrets.Secret
	// http sends the requests.
	http *http.Client
	// stored is the server with the stored token, which is traded for a transient one.
	stored *plex.Server
	// server is the server with the token in use, a transient one once traded, or nil before.
	server *plex.Server
	// layout is where each music section's tracks start, built on first use.
	layout []plexSection
	// acct is the source.
	acct accounts.Account
	// mu guards stored, server, layout, refreshedAt and noTransient.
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
// user removed gofi from the account's authorized devices.
var ErrSignedOut = errors.New("the Plex sign-in was revoked (run gofi source remove, then gofi source add plex)")

var (
	_ Server         = (*plexServer)(nil)
	_ plex.Connector = (*plexServer)(nil)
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
		acct: *acct, layout: nil,
		refreshedAt: time.Time{}, mu: sync.Mutex{}, layoutMu: sync.Mutex{}, noTransient: false,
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
//   - error: the trade failure other than an expired stored token, which Refresh handles.
func (s *plexServer) Current(ctx context.Context) (*plex.Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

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
//   - error: [ErrSignedOut] when gofi's sign-in was revoked, or the failure.
func (s *plexServer) Refresh(ctx context.Context) (*plex.Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.refreshedAt.IsZero() && time.Since(s.refreshedAt) < refreshCooldown && s.server != nil {
		return s.server, nil
	}

	// A transient token ends when the server restarts. The stored token may still trade for a
	// new one, which needs no trip to plex.tv.
	transient, err := s.trade(ctx, s.stored)
	if err == nil {
		s.server, s.refreshedAt = transient, time.Now()

		return transient, nil
	}

	pms, err := s.renew(ctx)
	if err != nil {
		return nil, err
	}

	s.stored = pms

	transient, err = s.trade(ctx, pms)
	if err != nil {
		transient = pms
	}

	s.server, s.refreshedAt = transient, time.Now()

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

// renew asks plex.tv for the server's current token with the account token, and keeps it in
// the secrets store. The caller holds mu.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *plex.Server: the server with its current token.
//   - error: [ErrSignedOut] when plex.tv refuses the account token, or the failure.
func (s *plexServer) renew(ctx context.Context) (*plex.Server, error) {
	token, err := s.serverToken(ctx, s.account)
	if errors.Is(err, plex.ErrExpired) {
		return nil, fmt.Errorf("%s: %w", s.acct.Name, ErrSignedOut)
	}

	if err != nil {
		return nil, fmt.Errorf("renew Plex server token: %w", err)
	}

	pms, err := plex.NewServer(s.http, s.acct.URL, s.acct.Extra[ExtraPlexClient], token)
	if err != nil {
		return nil, fmt.Errorf("renew Plex server token: %w", err)
	}

	err = s.creds.Set(ctx, secrets.Item(s.acct.ID, FieldPlexToken), token)
	if err != nil {
		return nil, fmt.Errorf("keep renewed Plex token: %w", err)
	}

	return pms, nil
}

// serverToken finds this server's access token on the account.
//
// Parameters:
//   - ctx: bounds the call.
//   - account: the account token.
//
// Returns:
//   - secrets.Secret: the server's token.
//   - error: [plex.ErrUnreachable] when the account no longer has the server, or the call failure.
func (s *plexServer) serverToken(ctx context.Context, account secrets.Secret) (secrets.Secret, error) {
	found, err := s.tv.Servers(ctx, account)
	if err != nil {
		return secrets.Secret{}, err //nolint:wrapcheck // Refresh names what failed.
	}

	for _, resource := range found {
		if resource.ClientIdentifier == s.acct.Extra[ExtraPlexMachine] && resource.AccessToken != "" {
			return secrets.New(resource.AccessToken), nil
		}
	}

	return secrets.Secret{}, plex.ErrUnreachable
}

// trade trades a server's token for a transient one. A server that refuses to issue one gets
// the token itself back, and is not asked again. The caller holds mu.
//
// Parameters:
//   - ctx: bounds the trade.
//   - server: the server with the token to trade.
//
// Returns:
//   - *plex.Server: the server with a transient token, or server itself when the server will
//     not issue one.
//   - error: [plex.ErrExpired] when the token is refused, or the call failure.
func (s *plexServer) trade(ctx context.Context, server *plex.Server) (*plex.Server, error) {
	if s.noTransient {
		return server, nil
	}

	transient, err := tradeToken(ctx, server)
	if errors.Is(err, plex.ErrForbidden) {
		s.noTransient = true

		return server, nil
	}

	if err != nil {
		return nil, err
	}

	return transient, nil
}

// tradeToken trades a server's token for a transient one, within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - server: the server with the token to trade.
//
// Returns:
//   - *plex.Server: the server with the transient token.
//   - error: [plex.ErrExpired] when the token is refused, or the call failure.
func tradeToken(ctx context.Context, server *plex.Server) (*plex.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	transient, err := server.Transient(ctx)
	if err != nil {
		return nil, fmt.Errorf("get a transient Plex token: %w", err)
	}

	return transient, nil
}
