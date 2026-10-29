// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
)

// TestSignIn covers the whole sign-in: a PIN, the link for the user, the claim waiting until
// approval and then returning the account token, and the account's servers.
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
	assert.Equal(t, testAccountToken, token.Reveal())

	servers, err := tv.Servers(ctx, token)
	require.NoError(t, err)
	require.Len(t, servers, 1, "only servers are listed")
	assert.Equal(t, testMachine, servers[0].ClientIdentifier)
	assert.True(t, bool(servers[0].Owned))
	assert.True(t, bool(servers[0].Connections[0].Local))

	_, err = tv.Servers(ctx, secrets.New("wrong"))
	require.ErrorIs(t, err, ErrExpired)
}

// TestLinkPIN covers a sign-in with a short code to enter at the link page, which says how long
// it stays valid.
func TestLinkPIN(t *testing.T) {
	t.Parallel()

	tv := newTestTV(t, newFakePlex(t))

	pin, err := tv.CreateLinkPIN(t.Context())
	require.NoError(t, err)
	assert.Equal(t, PIN{Code: "K7Q4", ID: 43, ExpiresIn: 900}, pin)
	assert.Equal(t, "https://plex.tv/link", plexkind.LinkPage)
}

// TestNewTVBadBase covers a plex.tv address that does not parse.
func TestNewTVBadBase(t *testing.T) {
	t.Parallel()

	_, err := NewTV(httpx.NewClient(), "::", testClient)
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
