// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
)

// TestServerLink covers a sign-in with the short code:
//   - The code and how long it stays valid.
//   - No server before approval.
//   - A wait that checks until the user approves it.
//   - The account's server reached with both tokens and the address of the fake plex.tv.
//   - The account token dropped once forgotten.
func TestServerLink(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 2, [2]int{1, 0})
	ctx := t.Context()

	link, err := StartLink(ctx, httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)
	assert.Equal(t, plextest.LinkCode, link.Code())
	assert.Equal(t, plextest.LinkExpiresIn*time.Second, link.ExpiresIn())

	_, err = link.Servers(ctx)
	require.ErrorIs(t, err, ErrNotLinked)

	require.NoError(t, link.Wait(ctx, time.Millisecond))

	servers, err := link.Servers(ctx)
	require.NoError(t, err)
	require.Len(t, Choices(servers), 1)

	acct, fields, err := link.reach(ctx, &servers[0])
	require.NoError(t, err)
	assert.Equal(t, fake.URL(), acct.URL)
	assert.Equal(t, fake.URL(), acct.Extra[ExtraTV], "a plex.tv other than the real one is kept")
	assert.Equal(t, plextest.Machine, acct.Extra[ExtraMachine])
	assert.Equal(t, fake.ServerToken(), fields[FieldToken].Reveal())

	link.Forget()

	_, err = link.Servers(ctx)
	require.ErrorIs(t, err, ErrNotLinked, "the account token is dropped once forgotten")
}

// TestOverlongPIN covers a PIN whose lifetime is too long for a Duration. It reads as one
// plex.tv did not give, so the wait has no deadline, rather than a lifetime that wraps into a
// deadline already past.
func TestOverlongPIN(t *testing.T) {
	t.Parallel()

	var link Link

	link.setPIN(PIN{Code: plextest.LinkCode, ID: 1, ExpiresIn: math.MaxInt})
	assert.Zero(t, link.ExpiresIn())
	assert.True(t, link.expires.IsZero())
}

// TestServerAuth covers a sign-in with the long code, which the link to approve carries. The
// sign-in says nothing of how long it stays valid.
func TestServerAuth(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})

	link, err := StartAuth(t.Context(), httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)
	assert.Contains(t, link.AuthURL(), "code=abcdefgh")
	assert.Zero(t, link.ExpiresIn())

	_, err = StartAuth(t.Context(), httpx.NewClient(), "::", "client-1")
	require.Error(t, err)

	_, err = StartLink(t.Context(), httpx.NewClient(), "::", "client-1")
	require.Error(t, err)
}

// TestServerLinkWaitEnds covers a wait nobody approves. In one, its context ends. In the other,
// its code expires and the wait says so.
func TestServerLinkWaitEnds(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 1000, [2]int{1, 0})
	ctx := t.Context()

	link, err := StartLink(ctx, httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)

	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()

	err = link.Wait(short, time.Millisecond)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, ErrLinkExpired)

	link.expires = time.Now().Add(20 * time.Millisecond)

	require.ErrorIs(t, link.Wait(ctx, time.Millisecond), ErrLinkExpired)
}

// TestServerChoices covers offering the servers the account owns, and every server when it owns
// none.
func TestServerChoices(t *testing.T) {
	t.Parallel()

	shared := Resource{Name: "Friend", Owned: false}
	own := Resource{Name: "Den", Owned: true}

	assert.Equal(t, []Resource{own}, Choices([]Resource{shared, own}))
	assert.Equal(t, []Resource{shared}, Choices([]Resource{shared}))
	assert.Empty(t, Choices(nil))
}

// TestLinkExpiredCategory covers an expired PIN reading as an expired sign-in code.
func TestLinkExpiredCategory(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, ErrLinkExpired, signin.ErrCodeExpired)
}
