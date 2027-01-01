// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tv

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerLink covers a sign-in with the short code:
//   - The code and how long it is valid.
//   - No server before approval.
//   - A wait that checks until the user approves it.
//   - The account's server reached with both tokens, the user's ID, and the address of the fake plex.tv.
//   - No account once plex.tv refuses to say who the user is.
//   - The account token dropped once forgotten.
func TestServerLink(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 2, [2]int{1, 0})
	ctx := t.Context()

	link, err := startLink(ctx, httpx.NewClient(), fake.URL(), "client-1", shortCode)
	require.NoError(t, err)
	assert.Equal(t, plextest.LinkCode, link.code())
	assert.Equal(t, plextest.LinkExpiresIn*time.Second, link.expiresIn())

	_, err = link.servers(ctx)
	require.ErrorIs(t, err, errNotLinked)

	require.NoError(t, link.wait(ctx, time.Millisecond))

	servers, err := link.servers(ctx)
	require.NoError(t, err)
	require.Len(t, offerable(servers), 1)

	acct, fields, err := link.reach(ctx, &servers[0])
	require.NoError(t, err)
	assert.Equal(t, fake.URL(), acct.URL)
	assert.Equal(t, fake.URL(), acct.Extra[ExtraTV], "a plex.tv other than the real one is kept")
	assert.Equal(t, plextest.Machine, acct.Extra[ExtraMachine])
	assert.Equal(t, plextest.UserID, acct.Extra[ExtraUser])
	assert.Equal(t, fake.ServerToken(), fields[FieldToken].Reveal())

	fake.Revoke()

	_, _, err = link.reach(ctx, &servers[0])
	require.ErrorIs(t, err, pms.ErrExpired, "plex.tv does not say who the user is")

	link.forget()

	_, err = link.servers(ctx)
	require.ErrorIs(t, err, errNotLinked, "the account token is dropped once forgotten")
}

// TestOverlongPIN covers a PIN whose lifetime is too long for a Duration. It reads as one plex.tv
// did not give, so the wait has no deadline, rather than a lifetime that wraps into a deadline
// already past.
func TestOverlongPIN(t *testing.T) {
	t.Parallel()

	var link pinLink

	link.setPIN(pinCode{Code: plextest.LinkCode, ID: 1, ExpiresIn: math.MaxInt})
	assert.Zero(t, link.expiresIn())
	assert.True(t, link.expires.IsZero())
}

// TestServerAuth covers a sign-in with the long code, which is part of the link to approve. The
// sign-in gives no time that the code is valid for.
func TestServerAuth(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})

	link, err := startLink(t.Context(), httpx.NewClient(), fake.URL(), "client-1", longCode)
	require.NoError(t, err)
	assert.Contains(t, link.authURL(), "code=abcdefgh")
	assert.Zero(t, link.expiresIn())

	_, err = startLink(t.Context(), httpx.NewClient(), "::", "client-1", longCode)
	require.Error(t, err)

	_, err = startLink(t.Context(), httpx.NewClient(), "::", "client-1", shortCode)
	require.Error(t, err)
}

// TestServerLinkWaitEnds covers a wait nobody approves, whose context ends, or whose code expires,
// which the wait says.
func TestServerLinkWaitEnds(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 1000, [2]int{1, 0})
	ctx := t.Context()

	link, err := startLink(ctx, httpx.NewClient(), fake.URL(), "client-1", shortCode)
	require.NoError(t, err)

	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()

	err = link.wait(short, time.Millisecond)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, errLinkExpired)

	link.expires = time.Now().Add(20 * time.Millisecond)

	require.ErrorIs(t, link.wait(ctx, time.Millisecond), errLinkExpired)
}

// TestLinkExpiredCategory covers an expired PIN reading as an expired sign-in code.
func TestLinkExpiredCategory(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, errLinkExpired, signin.ErrCodeExpired)
}
