// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// renew asks plex.tv for the server's current token with the account token, and keeps it in the
// secrets store. The caller holds the tokens slot.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *pms.MediaServer: the server with its current token.
//   - error: [tv.ErrSignedOut] when plex.tv refuses the account token, or the failure.
func (s *server) renew(ctx context.Context) (*pms.MediaServer, error) {
	token, err := s.serverToken(ctx, s.account)
	if errors.Is(err, pms.ErrExpired) {
		return nil, fmt.Errorf("%s: %w", s.acct.Name, tv.ErrSignedOut)
	}

	if err != nil {
		return nil, fmt.Errorf("renew Plex server token: %w", err)
	}

	media, err := pms.NewMediaServer(s.http, s.acct.URL, s.acct.Extra[tv.ExtraClient], token)
	if err != nil {
		return nil, fmt.Errorf("renew Plex server token: %w", err)
	}

	err = s.creds.Set(ctx, map[string]secrets.Secret{secrets.Item(s.acct.ID, tv.FieldToken): token})
	if err != nil {
		return nil, fmt.Errorf("keep renewed Plex token: %w", err)
	}

	return media, nil
}

// serverToken finds this server's access token on the account.
//
// Parameters:
//   - ctx: bounds the call.
//   - account: the account token.
//
// Returns:
//   - secrets.Secret: the server's token.
//   - error: [tv.ErrUnreachable] when the server is gone from the account, or the call failure.
func (s *server) serverToken(ctx context.Context, account secrets.Secret) (secrets.Secret, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	found, err := s.tv.Servers(ctx, account)
	if err != nil {
		return secrets.Secret{}, err
	}

	for _, resource := range found {
		if resource.ClientIdentifier == s.acct.Extra[tv.ExtraMachine] && resource.AccessToken != "" {
			return secrets.New(resource.AccessToken), nil
		}
	}

	return secrets.Secret{}, tv.ErrUnreachable
}

// trade trades a server's token for a transient one. A server that refuses to issue one gets the
// token itself back, and is not asked again. The caller holds the tokens slot.
//
// Parameters:
//   - ctx: bounds the trade.
//   - server: the server with the token to trade.
//
// Returns:
//   - *pms.MediaServer: the server with a transient token, or server itself when the server will
//     not issue one.
//   - error: [pms.ErrExpired] when the token is refused, or the call failure.
func (s *server) trade(ctx context.Context, server *pms.MediaServer) (*pms.MediaServer, error) {
	if s.noTransient {
		return server, nil
	}

	transient, err := tradeToken(ctx, server)
	if errors.Is(err, pms.ErrForbidden) {
		s.noTransient = true

		return server, nil
	}

	if err != nil {
		return nil, err
	}

	return transient, nil
}

// failing reports whether the last renewal's failure still stands. It always stands once gofi's
// sign-in is revoked, and otherwise during the cooldown. The caller holds the tokens slot.
//
// Returns:
//   - bool: whether Refresh reports the failure again without asking anyone.
func (s *server) failing() bool {
	return errors.Is(s.failure, tv.ErrSignedOut) || (s.failure != nil && time.Since(s.failedAt) < refreshCooldown)
}

// retrade trades the stored token for a new transient one, such as after a server restart ends the
// transient token in use.
//
// That needs no trip to plex.tv. A server that issues no transient tokens refused the stored token
// itself, so it is not asked. The caller holds the tokens slot.
//
// Parameters:
//   - ctx: bounds the trade.
//
// Returns:
//   - *pms.MediaServer: the server with the new transient token, when ok.
//   - bool: whether the trade worked.
func (s *server) retrade(ctx context.Context) (*pms.MediaServer, bool) {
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
//   - error: the context's end, when the slot was not free before then.
func (s *server) lock(ctx context.Context) error {
	select {
	case s.tokens <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the Plex token: %w", context.Cause(ctx))
	}
}

// unlock gives back the tokens slot.
func (s *server) unlock() {
	<-s.tokens
}

// tradeToken trades a server's token for a transient one, within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - server: the server with the token to trade.
//
// Returns:
//   - *pms.MediaServer: the server with the transient token.
//   - error: [pms.ErrExpired] when the token is refused, or the call failure.
func tradeToken(ctx context.Context, server *pms.MediaServer) (*pms.MediaServer, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	transient, err := server.Transient(ctx)
	if err != nil {
		return nil, fmt.Errorf("get a transient Plex token: %w", err)
	}

	return transient, nil
}
