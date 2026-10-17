// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Keeper keeps a session's refresh token in the secrets store.
type Keeper interface {
	// Stored returns the refresh token the store holds now.
	//
	// Parameters:
	//   - ctx: bounds the read.
	//
	// Returns:
	//   - secrets.Secret: the token.
	//   - error: the read's failure.
	Stored(ctx context.Context) (secrets.Secret, error)
	// Keep stores the refresh token that replaced the one a renewal spent.
	//
	// Parameters:
	//   - ctx: bounds the write.
	//   - refresh: the new refresh token.
	//
	// Returns:
	//   - error: the write's failure.
	Keep(ctx context.Context, refresh secrets.Secret) error
}

// Session keeps an access token working for one signed-in account. [Session.Access] renews it a
// minute before it expires, and once more when the API refuses it, and it is the one place the
// account's refresh token is spent. One renewal runs at a time, so two calls never spend the same
// token, and a call that waits for one uses the token it gave. It is safe for concurrent use.
//
// SoundCloud spends a refresh token the moment it answers a renewal, so a renewal is made to
// survive what can go wrong after that answer:
//   - The renewal and the write of the new refresh token run on a context the caller's
//     cancellation does not reach, with a timeout of their own, so a skipped track or a search
//     that timed out never drops a token SoundCloud already replaced.
//   - The new refresh token replaces the spent one in memory first, and the [Keeper] stores it
//     at once, before the new access token is handed out.
//   - A store that does not take it, such as a locked keyring, leaves it in memory, where it
//     keeps the session working. Every later call writes it again until the store takes it, and
//     [Session.Unsaved] says why it has not yet.
//   - A renewal SoundCloud refuses reads the store once, and a token another session kept there,
//     such as a sign-in again from the Sources view, replaces the one held and is tried.
//
// What is left is a crash in the moment between SoundCloud's answer and the write. The store
// then holds the spent token, the next renewal is refused with [ErrSignedOut], and signing in
// again, with the client ID and secret the store still keeps, restores the account with its ID
// and its songs in the queue.
type Session struct {
	// expires is when access stops working.
	expires time.Time
	// client is the app.
	client *Client
	// keeper stores the refresh token.
	keeper Keeper
	// unsaved is why the refresh token held is not in the store yet, or nil.
	unsaved error
	// slot lets one renewal run at a time.
	slot chan struct{}
	// refresh is the refresh token SoundCloud accepts now.
	refresh secrets.Secret
	// access is the access token, or empty before the first renewal.
	access secrets.Secret
	// mu guards the fields above for readers outside the slot. Only the holder of the slot
	// changes them.
	mu sync.Mutex
}

// Renewal timing.
const (
	// renewEarly is how long before its expiry an access token is renewed.
	renewEarly = time.Minute
	// renewTimeout bounds a renewal and the write of its refresh token together.
	renewTimeout = time.Minute
)

// Session returns a session for an account signed in to the app.
//
// Parameters:
//   - keeper: stores the refresh tokens that renewals give.
//   - token: the refresh token, and the access token when one is at hand, such as right after
//     the sign-in.
//
// Returns:
//   - *Session: the session.
func (c *Client) Session(keeper Keeper, token Token) *Session {
	return &Session{
		expires: token.Expires, client: c, keeper: keeper, unsaved: nil, slot: make(chan struct{}, 1),
		refresh: token.Refresh, access: token.Access, mu: sync.Mutex{},
	}
}

// Access returns an access token that works: the one held, unless it is about to expire or is
// the one the API refused, which a renewal replaces. A refresh token a store did not take yet is
// written again first.
//
// Parameters:
//   - ctx: bounds the wait for a renewal another call runs. A renewal this call starts outlives
//     it, within its own timeout.
//   - refused: the access token the API refused, or empty.
//
// Returns:
//   - secrets.Secret: the access token.
//   - error: as [Client.Refresh] returns, or the cause of ctx when it ended while waiting.
func (s *Session) Access(ctx context.Context, refused secrets.Secret) (secrets.Secret, error) {
	select {
	case s.slot <- struct{}{}:
	case <-ctx.Done():
		return secrets.Secret{}, fmt.Errorf("wait for the SoundCloud sign-in: %w", context.Cause(ctx))
	}

	defer func() { <-s.slot }()

	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), renewTimeout)
	defer cancel()

	if s.Unsaved() != nil {
		s.save(work)
	}

	stale := !refused.Empty() && refused.Reveal() == s.access.Reveal()
	if !s.access.Empty() && !stale && time.Until(s.expires) > renewEarly {
		return s.access, nil
	}

	err := s.renew(work)
	if err != nil {
		return secrets.Secret{}, err
	}

	return s.access, nil
}

// Unsaved returns why the refresh token the session holds is not in the secrets store yet.
//
// Returns:
//   - error: the store's last failure to take it, or nil when the store holds it.
func (s *Session) Unsaved() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.unsaved
}

// renew spends the refresh token for a new access token, and keeps the refresh token that
// replaces it. A refresh token SoundCloud refuses gives way to a different one the store holds,
// which is tried once. The caller holds the slot.
//
// Parameters:
//   - ctx: bounds the renewal and the write, beyond the caller's cancellation.
//
// Returns:
//   - error: as [Client.Refresh] returns.
func (s *Session) renew(ctx context.Context) error {
	token, err := s.client.Refresh(ctx, s.refresh)
	if errors.Is(err, ErrSignedOut) {
		stored, readErr := s.keeper.Stored(ctx)
		if readErr == nil && !stored.Empty() && stored.Reveal() != s.refresh.Reveal() {
			s.set(func() { s.refresh, s.unsaved = stored, nil })

			token, err = s.client.Refresh(ctx, stored)
		}
	}

	if err != nil {
		return err
	}

	spent := s.refresh

	s.set(func() {
		s.access, s.expires = token.Access, token.Expires

		if !token.Refresh.Empty() {
			s.refresh = token.Refresh
		}
	})

	if !token.Refresh.Empty() && token.Refresh.Reveal() != spent.Reveal() {
		s.save(ctx)
	}

	return nil
}

// save has the keeper store the refresh token held, and remembers the failure when it cannot.
// The caller holds the slot.
//
// Parameters:
//   - ctx: bounds the write.
func (s *Session) save(ctx context.Context) {
	err := s.keeper.Keep(ctx, s.refresh)
	if err != nil {
		err = fmt.Errorf("keep the renewed SoundCloud sign-in: %w", err)
	}

	s.set(func() { s.unsaved = err })
}

// set changes the session's fields under its lock. The caller holds the slot.
//
// Parameters:
//   - change: the change.
func (s *Session) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change()
}
