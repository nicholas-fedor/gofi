// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// TestShareable covers the feeds a list holds by default, which are the public podcasts'. A
// private podcast and a row that still holds an address with credentials are left out and
// counted.
func TestShareable(t *testing.T) {
	t.Parallel()

	all := []Podcast{
		{Title: "Public", FeedURL: "https://feeds.example/public.xml"},
		{Title: "Private", FeedURL: "https://feeds.example/private.xml#0123456789abcdef", Private: true},
		{Title: "Legacy", FeedURL: "https://feeds.example/legacy.xml?auth=" + testToken},
	}

	public, left := Shareable(all)
	assert.Equal(t, 2, left)
	assert.Equal(t, []feed.Outline{{Title: "Public", URL: "https://feeds.example/public.xml"}}, public)
}

// TestRevealed covers a list the user asks to hold the private feeds:
//   - each private podcast's feed gets its full address from the secrets store.
//   - a row that holds its own address keeps it.
//   - the podcasts given stay as they were.
//   - a missing item fails, naming the podcast without an address.
func TestRevealed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	creds := secretstest.NewMemory()
	require.NoError(t, creds.Set(ctx, map[string]secrets.Secret{private.FeedItem(2): secrets.New("https://feeds.example/private.xml?auth=" + testToken)}))

	all := []Podcast{
		{ID: 1, Title: "Public", FeedURL: "https://feeds.example/public.xml"},
		{ID: 2, Title: "Private", FeedURL: "https://feeds.example/private.xml#0123456789abcdef", Private: true},
	}

	revealed, err := Revealed(ctx, creds, all)
	require.NoError(t, err)
	assert.Equal(t, []feed.Outline{
		{Title: "Public", URL: "https://feeds.example/public.xml"},
		{Title: "Private", URL: "https://feeds.example/private.xml?auth=" + testToken},
	}, revealed)
	assert.Equal(t, "https://feeds.example/private.xml#0123456789abcdef", all[1].FeedURL)

	_, err = Revealed(ctx, secretstest.NewMemory(), all)
	require.ErrorIs(t, err, secrets.ErrNotFound)
	assert.Contains(t, err.Error(), "Private")
}
