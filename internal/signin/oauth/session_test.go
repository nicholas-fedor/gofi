// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// rotating is a token endpoint whose refresh tokens are single use.
type rotating struct {
	// valid holds the refresh tokens it accepts.
	valid map[string]bool
	// during runs inside every renewal before it answers, or is nil.
	during func()
	// latest is the last refresh token it issued.
	latest string
	// expiresIn is how long the access tokens it gives last.
	expiresIn time.Duration
	// issued counts the refresh tokens it issued.
	issued int
	// refreshes counts the renewals it answered.
	refreshes int
	// mu guards everything above.
	mu sync.Mutex
	// revoked refuses every renewal.
	revoked bool
}

// errRefused is the endpoint's refusal of a refresh token it does not accept.
var errRefused = errors.New("refresh token refused")

// refreshItem is the secrets store item the tests keep the refresh token in.
const refreshItem = "account-1-refresh-token"

// newRotating returns an endpoint whose access tokens last expiresIn, with one refresh token
// issued.
//
// Parameters:
//   - expiresIn: how long the access tokens last.
//
// Returns:
//   - *rotating: the endpoint.
func newRotating(expiresIn time.Duration) *rotating {
	r := &rotating{valid: map[string]bool{}, expiresIn: expiresIn}
	r.issue()

	return r
}

// Refresh spends refresh and answers with a new access token and a new refresh token, or refuses a
// token it does not accept. It fails as ctx does once ctx ends during the renewal.
//
// Parameters:
//   - ctx: bounds the renewal.
//   - refresh: the refresh token.
//
// Returns:
//   - Token: the new tokens.
//   - error: the refusal, or the cause of ctx.
func (r *rotating) Refresh(ctx context.Context, refresh secrets.Secret) (Token, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.revoked || !r.valid[refresh.Reveal()] {
		return Token{}, fmt.Errorf("renew the sign-in: %w", errRefused)
	}

	delete(r.valid, refresh.Reveal())
	r.refreshes++
	next := r.issue()

	if r.during != nil {
		r.during()
	}

	if ctx.Err() != nil {
		return Token{}, context.Cause(ctx)
	}

	return Token{
		Expires: time.Now().Add(r.expiresIn), Access: secrets.New("access-" + strconv.Itoa(r.refreshes)),
		Refresh: secrets.New(next),
	}, nil
}

// issue issues a refresh token the endpoint accepts. The caller holds the lock or owns r.
//
// Returns:
//   - string: the token.
func (r *rotating) issue() string {
	r.issued++
	r.latest = "refresh-" + strconv.Itoa(r.issued)
	r.valid[r.latest] = true

	return r.latest
}

// state returns the latest refresh token issued and how many renewals were answered.
//
// Returns:
//   - string: the token.
//   - int: the renewals.
func (r *rotating) state() (string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.latest, r.refreshes
}

// session returns a session over endpoint. The store keeps its refresh token, the endpoint's
// latest.
//
// Parameters:
//   - t: the test.
//   - endpoint: the token endpoint.
//
// Returns:
//   - *Session: the session.
//   - *secretstest.Memory: the store.
func session(t *testing.T, endpoint *rotating) (*Session, *secretstest.Memory) {
	t.Helper()

	creds := secretstest.NewMemory()
	latest, _ := endpoint.state()
	require.NoError(t, creds.Set(t.Context(), map[string]secrets.Secret{refreshItem: secrets.New(latest)}))

	token := Token{Expires: time.Time{}, Access: secrets.Secret{}, Refresh: secrets.New(latest)}

	return NewSession(endpoint, StoreKeeper{Creds: creds, Item: refreshItem}, &token), creds
}

// stored returns the refresh token the store keeps.
//
// Parameters:
//   - t: the test.
//   - creds: the store.
//
// Returns:
//   - string: the token.
func stored(t *testing.T, creds *secretstest.Memory) string {
	t.Helper()

	value, err := creds.Get(t.Context(), refreshItem)
	require.NoError(t, err)

	return value.Reveal()
}

// TestSessionRotates covers a renewal:
//   - it spends the stored refresh token.
//   - the store keeps the one that replaced it at once.
//   - the access token is reused until it is about to expire.
//   - a refused access token is renewed.
func TestSessionRotates(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(30 * time.Second)
	sess, creds := session(t, endpoint)
	first := stored(t, creds)

	access, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.NotEqual(t, first, stored(t, creds), "the new refresh token is kept")

	latest, _ := endpoint.state()
	assert.Equal(t, latest, stored(t, creds))
	require.NoError(t, sess.Unsaved())

	// An access token that lasts 30 seconds is within a minute of its expiry, and every call renews
	// it.
	again, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.NotEqual(t, access.Reveal(), again.Reveal())

	endpoint.mu.Lock()
	endpoint.expiresIn = time.Hour
	endpoint.mu.Unlock()

	held, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)

	same, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	assert.Equal(t, held.Reveal(), same.Reveal(), "a fresh access token is reused")

	_, refreshes := endpoint.state()
	assert.Equal(t, 3, refreshes)

	renewed, err := sess.Access(t.Context(), same)
	require.NoError(t, err)
	assert.NotEqual(t, same.Reveal(), renewed.Reveal(), "a refused access token is renewed")
}

// TestSessionRenewsOnce covers calls that need a renewal at once. One renewal runs, and the others
// use the token it gave. No call spends a refresh token another already spent.
func TestSessionRenewsOnce(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(time.Hour)
	sess, creds := session(t, endpoint)

	var wg sync.WaitGroup

	tokens := make([]string, 8)
	errs := make([]error, len(tokens))

	for i := range tokens {
		wg.Go(func() {
			token, err := sess.Access(t.Context(), secrets.Secret{})
			tokens[i], errs[i] = token.Reveal(), err
		})
	}

	wg.Wait()

	for i := range tokens {
		require.NoError(t, errs[i])
		assert.Equal(t, tokens[0], tokens[i])
	}

	latest, refreshes := endpoint.state()
	assert.Equal(t, 1, refreshes)
	assert.Equal(t, latest, stored(t, creds))
}

// TestSessionOutlivesCancel covers a caller whose context ends at the moment of the service's
// answer to a renewal. The renewal still finishes and the store keeps the new refresh token. The
// one the service spent is never the one left.
func TestSessionOutlivesCancel(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(time.Hour)
	sess, creds := session(t, endpoint)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	endpoint.during = cancel

	_, err := sess.Access(ctx, secrets.Secret{})
	require.NoError(t, err)

	latest, _ := endpoint.state()
	assert.Equal(t, latest, stored(t, creds), "the renewal was kept after the caller left")
}

// TestSessionStoreDown covers a store that cannot take the renewed refresh token:
//   - the session keeps the new token in memory and works on.
//   - the spent one is never sent again.
//   - Unsaved says why.
//   - once the store is back, the next call writes the token the session holds.
func TestSessionStoreDown(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(30 * time.Second)
	sess, creds := session(t, endpoint)
	spent := stored(t, creds)

	creds.SetDown(true)

	_, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.Error(t, sess.Unsaved())

	_, err = sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err, "the second renewal spends the token held in memory")

	_, refreshes := endpoint.state()
	assert.Equal(t, 2, refreshes)

	creds.SetDown(false)
	assert.Equal(t, spent, stored(t, creds), "the store missed both renewals")

	_, err = sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.NoError(t, sess.Unsaved())

	latest, _ := endpoint.state()
	assert.Equal(t, latest, stored(t, creds), "the store caught up")
}

// TestSessionSavesLater covers a refresh token the store could not take while the access token still
// works. Each later call writes it again without a renewal, until the store takes it.
func TestSessionSavesLater(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(time.Hour)
	sess, creds := session(t, endpoint)
	spent := stored(t, creds)

	creds.SetDown(true)

	access, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.Error(t, sess.Unsaved())

	same, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.Error(t, sess.Unsaved(), "the store is still down")
	assert.Equal(t, access.Reveal(), same.Reveal())

	creds.SetDown(false)
	require.Equal(t, spent, stored(t, creds), "the store missed the renewal")

	same, err = sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)
	require.NoError(t, sess.Unsaved())
	assert.Equal(t, access.Reveal(), same.Reveal())

	latest, refreshes := endpoint.state()
	assert.Equal(t, 1, refreshes, "no renewal ran again")
	assert.Equal(t, latest, stored(t, creds), "the store caught up")
}

// TestSessionCrashBeforeWrite covers the moment gofi cannot cover, a crash between the service's
// answer and the write. The store keeps the spent token, and a session built from it is refused as
// signed out, which signing in again fixes.
func TestSessionCrashBeforeWrite(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(time.Hour)
	sess, creds := session(t, endpoint)
	spent := stored(t, creds)

	// This is the renewal of the crashed process, which the service answers and nothing writes.
	_, err := endpoint.Refresh(t.Context(), secrets.New(spent))
	require.NoError(t, err)

	_, err = sess.Access(t.Context(), secrets.Secret{})
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, spent, stored(t, creds))
}

// TestSessionAdoptsStored covers a refresh token another session kept in the store. The renewal the
// service refuses tries the stored token once, which works. A store with the same refused token
// leaves the session signed out.
func TestSessionAdoptsStored(t *testing.T) {
	t.Parallel()

	endpoint := newRotating(time.Hour)
	sess, creds := session(t, endpoint)

	endpoint.mu.Lock()
	again := endpoint.issue()
	endpoint.valid = map[string]bool{again: true}
	endpoint.mu.Unlock()

	require.NoError(t, creds.Set(t.Context(), map[string]secrets.Secret{refreshItem: secrets.New(again)}))

	access, err := sess.Access(t.Context(), secrets.Secret{})
	require.NoError(t, err)

	latest, _ := endpoint.state()
	assert.Equal(t, latest, stored(t, creds))

	endpoint.mu.Lock()
	endpoint.revoked = true
	endpoint.mu.Unlock()

	_, err = sess.Access(t.Context(), access)
	require.ErrorIs(t, err, errRefused)
}

// TestSessionWaitEnds covers a call that waits for another's renewal while its own context ends,
// which gives up with the context's cause.
func TestSessionWaitEnds(t *testing.T) {
	t.Parallel()

	sess, _ := session(t, newRotating(time.Hour))

	sess.slot <- struct{}{}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := sess.Access(ctx, secrets.Secret{})
	require.ErrorIs(t, err, context.Canceled)

	<-sess.slot
}

// TestMemoryKeeper covers a sign-in's refresh token held in memory until it is dropped.
func TestMemoryKeeper(t *testing.T) {
	t.Parallel()

	var keeper MemoryKeeper

	held, err := keeper.Stored(t.Context())
	require.NoError(t, err)
	assert.True(t, held.Empty())

	require.NoError(t, keeper.Keep(t.Context(), secrets.New("refresh-1")))

	held, err = keeper.Stored(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "refresh-1", held.Reveal())

	keeper.Drop()

	held, err = keeper.Stored(t.Context())
	require.NoError(t, err)
	assert.True(t, held.Empty())
}
