// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// renew asks plex.tv for the server's current token with the account token, and keeps it in
// the secrets store. The caller holds the tokens slot.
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
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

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
// the token itself back, and is not asked again. The caller holds the tokens slot.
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

// failing reports whether the last renewal's failure still stands: for good once gofi's sign-in
// is revoked, and otherwise during the cooldown. The caller holds the tokens slot.
//
// Returns:
//   - bool: whether Refresh reports the failure again without asking anyone.
func (s *plexServer) failing() bool {
	return errors.Is(s.failure, ErrSignedOut) || (s.failure != nil && time.Since(s.failedAt) < refreshCooldown)
}

// retrade trades the stored token for a new transient one, as after a server restart ends the
// transient token in use. That needs no trip to plex.tv. A server that issues no transient tokens
// refused the stored token itself, so it is not asked. The caller holds the tokens slot.
//
// Parameters:
//   - ctx: bounds the trade.
//
// Returns:
//   - *plex.Server: the server with the new transient token, when ok.
//   - bool: whether the trade worked.
func (s *plexServer) retrade(ctx context.Context) (*plex.Server, bool) {
	if s.noTransient {
		return nil, false
	}

	transient, err := s.trade(ctx, s.stored)
	if err != nil {
		return nil, false
	}

	s.server, s.refreshedAt, s.failure = transient, time.Now(), nil

	return transient, true
}

// lock takes the tokens slot, or gives up when ctx ends first.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - error: the context's end, when the slot stayed taken.
func (s *plexServer) lock(ctx context.Context) error {
	select {
	case s.tokens <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the Plex token: %w", context.Cause(ctx))
	}
}

// unlock gives back the tokens slot.
func (s *plexServer) unlock() {
	<-s.tokens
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
