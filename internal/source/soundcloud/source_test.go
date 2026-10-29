// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// fakeHTTP returns an HTTP client for tests that send nothing.
func fakeHTTP() *http.Client {
	return &http.Client{}
}

// TestSummary covers the card's summary of the username and the playlists the Playlists view
// lists, Likes and Reposts among them. It also covers a store that could not keep a renewed
// refresh token. The summary reports it while the account works on.
func TestSummary(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, creds := connected(t, fake)

	described, err := src.Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "nick, 5 playlists", described)

	creds.SetDown(true)
	fake.DropAccess()

	_, err = src.Summary(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SoundCloud: keep the renewed sign-in")

	_, err = src.Describe(t.Context())
	require.Error(t, err)

	creds.SetDown(false)

	summary, err := src.Summary(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 5, summary.Playlists)

	assert.Equal(t, "nick, 1 playlist", Summary{User: "nick", Playlists: 1}.String())
}

// TestNotes covers the notes starting over once they hold as many refs as they keep.
func TestNotes(t *testing.T) {
	t.Parallel()

	kept := newNotes()
	for i := range maxNotes {
		kept.byRef[string(rune(i))] = note{}
	}

	kept.keep("soundcloud:tracks:1", note{artwork: "a"})

	found, ok := kept.get("soundcloud:tracks:1")
	assert.True(t, ok)
	assert.Equal(t, "a", found.artwork)
	assert.Len(t, kept.byRef, 1)
}
