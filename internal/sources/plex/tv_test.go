// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// TestSignIn covers the whole sign-in: a PIN registering the device key, the link for the user,
// the claim waiting until approval and then returning the account token, a refresh, and the
// account's servers.
func TestSignIn(t *testing.T) {
	t.Parallel()

	fake := newFakePlex(t)
	tv := newTestTV(t, fake)
	ctx := t.Context()

	pin, err := tv.CreatePIN(ctx)
	require.NoError(t, err)
	assert.Equal(t, PIN{Code: "abcdefgh", ID: 42}, pin)

	link := tv.AuthURL(pin)
	assert.True(t, strings.HasPrefix(link, "https://app.plex.tv/auth#?"))
	assert.Contains(t, link, "code=abcdefgh")
	assert.Contains(t, link, "clientID="+testClient)

	_, err = tv.Claim(ctx, pin)
	require.ErrorIs(t, err, ErrPending)

	fake.approve()

	token, err := tv.Claim(ctx, pin)
	require.NoError(t, err)
	assert.Equal(t, testAccountJWT, token.Reveal())

	refreshed, err := tv.Refresh(ctx)
	require.NoError(t, err)
	assert.Equal(t, testRefreshedJWT, refreshed.Reveal())

	servers, err := tv.Servers(ctx, refreshed)
	require.NoError(t, err)
	require.Len(t, servers, 1, "only servers are listed")
	assert.Equal(t, testMachine, servers[0].ClientIdentifier)
	assert.True(t, bool(servers[0].Owned))
	assert.True(t, bool(servers[0].Connections[0].Local))

	_, err = tv.Servers(ctx, secrets.New("wrong"))
	require.ErrorIs(t, err, ErrExpired)
}

// TestNewTVBadBase covers a plex.tv address that does not parse.
func TestNewTVBadBase(t *testing.T) {
	t.Parallel()

	key, err := NewKey()
	require.NoError(t, err)

	_, err = NewTV(httpx.NewClient(), "::", testClient, key)
	require.ErrorIs(t, err, ErrBadResponse)
}

// TestFlexBool covers every form Plex sends a flag in.
func TestFlexBool(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{`true`: true, `false`: false, `1`: true, `0`: false, `"1"`: true, `"0"`: false, `null`: false} {
		var flag flexBool

		require.NoError(t, flag.UnmarshalJSON([]byte(raw)), raw)
		assert.Equal(t, want, bool(flag), raw)
	}

	var flag flexBool

	require.Error(t, flag.UnmarshalJSON([]byte(`[1]`)))
	require.Error(t, flag.UnmarshalJSON([]byte(`nope`)))
}
