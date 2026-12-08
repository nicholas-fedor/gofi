// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Session keeps an access token working for one signed-in account. [Session.Access] renews it a
// minute before it expires, and once more when the service refuses it. It is the one place the
// account's refresh token is spent. One renewal runs at a time, so two calls never spend the
// same token. A call that waits for a renewal uses the token it gave. It is safe for concurrent
// use.
//
// A service such as SoundCloud spends a refresh token with its answer to a renewal. For such a
// service, the renewal is made to survive what can go wrong after that answer:
//   - The renewal and the write of the new refresh token run on a context the caller's
//     cancellation does not reach. They have their own timeout of one minute, so a skipped track
//     or a search that timed out never drops a token the service already replaced.
//   - The new refresh token replaces the spent one in memory first. The [Keeper] keeps it at
//     once, before the new access token is handed out.
//   - A keeper that does not take it leaves it in memory, where it keeps the session working. A
//     locked keyring is such a keeper. Every later call writes it again until the keeper takes
//     it, and [Session.Unsaved] says why it has not yet.
//   - A renewal that fails reads the keeper once. A token another session kept there replaces
//     the one held and is tried. A sign-in again from the Sources view keeps such a token.
//
// What is left is a crash in the moment between the service's answer and the write. The store
// then has the spent token, and the next renewal is refused. Signing in again restores the
// account.
type Session struct {
	// expires is when access stops working.
	expires time.Time
	// refresher renews the tokens.
	refresher Refresher
	// keeper stores the refresh token.
	keeper Keeper
	// unsaved is why the refresh token held is not in the store yet, or nil.
	unsaved error
	// slot lets one renewal run at a time.
	slot chan struct{}
	// refresh is the refresh token the service accepts now.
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

// NewSession returns a session for a signed-in account.
//
// Parameters:
//   - refresher: renews the tokens, as the service's token endpoint does.
//   - keeper: keeps the refresh tokens that renewals give.
//   - token: the refresh token, and the access token when one is at hand, such as right after
//     the sign-in.
//
// Returns:
//   - *Session: the session.
func NewSession(refresher Refresher, keeper Keeper, token *Token) *Session {
	return &Session{
		expires: token.Expires, refresher: refresher, keeper: keeper, unsaved: nil, slot: make(chan struct{}, 1),
		refresh: token.Refresh, access: token.Access, mu: sync.Mutex{},
	}
}

// Access returns an access token that works. That is the session's current one, unless it is
// about to expire or is the one the API refused. A renewal replaces such a token. A refresh token
// a store did not take yet is written again first.
//
// Parameters:
//   - ctx: bounds the wait for a renewal another call runs. A renewal this call starts goes on
//     after the context ends, within its own timeout.
//   - refused: the access token the API refused, or empty.
//
// Returns:
//   - secrets.Secret: the access token.
//   - error: as the refresher returns, or the cause of ctx when it ended while waiting.
func (s *Session) Access(ctx context.Context, refused secrets.Secret) (secrets.Secret, error) {
	select {
	case s.slot <- struct{}{}:
	case <-ctx.Done():
		return secrets.Secret{}, fmt.Errorf("wait for the sign-in: %w", context.Cause(ctx))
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
// replaces it. A renewal that fails gives way to a different refresh token the keeper holds,
// which is tried once. The caller holds the slot.
//
// Parameters:
//   - ctx: bounds the renewal and the write, beyond the caller's cancellation.
//
// Returns:
//   - error: as the refresher returns.
func (s *Session) renew(ctx context.Context) error {
	token, err := s.refresher.Refresh(ctx, s.refresh)
	if err != nil {
		stored, readErr := s.keeper.Stored(ctx)
		if readErr == nil && !stored.Empty() && stored.Reveal() != s.refresh.Reveal() {
			s.set(func() { s.refresh, s.unsaved = stored, nil })

			token, err = s.refresher.Refresh(ctx, stored)
		}
	}

	if err != nil {
		return err //nolint:wrapcheck // The refresher names the service and what failed.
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

// save has the keeper store the session's refresh token, and remembers the failure when the
// keeper cannot. The caller holds the slot.
//
// Parameters:
//   - ctx: bounds the write.
func (s *Session) save(ctx context.Context) {
	err := s.keeper.Keep(ctx, s.refresh)
	if err != nil {
		err = fmt.Errorf("keep the renewed sign-in: %w", err)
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
