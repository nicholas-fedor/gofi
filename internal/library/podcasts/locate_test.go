// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
)

// TestEnclosurePublic covers a public feed's episode, whose audio address is its row's, with
// nothing fetched.
func TestEnclosurePublic(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	feeds := newFeedServer(t, rssFeed)
	lib, podcast := addFeed(t, db, feeds)

	episodes, err := Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)

	address, err := lib.Enclosure(t.Context(), &episodes[0])
	require.NoError(t, err)
	assert.Equal(t, feeds.server.URL+"/audio/200.mp3", address)

	requests, _ := feeds.counts()
	assert.Equal(t, 1, requests, "only the add fetched the feed")

	image, err := lib.Image(t.Context(), &podcast)
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.example/cover.jpg", image)
}

// TestEnclosurePrivate covers a private feed's episodes, whose audio addresses are found by
// their GUIDs:
//   - the add's fetch gives them to its library.
//   - another library fetches the whole feed once for the first of them. It finds the next in
//     memory, the one without a GUID of its own too.
//   - the cover art comes from the same fetch.
func TestEnclosurePrivate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	creds := useMemory(lib)

	podcast, err := lib.AddPrivate(ctx, host.PathURL())
	require.NoError(t, err)

	episodes, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)

	address, err := lib.Enclosure(ctx, &episodes[0])
	require.NoError(t, err)
	assert.Equal(t, host.server.URL+"/audio/2.mp3?sig="+testToken, address)
	assert.Equal(t, 1, host.Requests(), "the add's fetch gave the address")

	later := NewLibrary(db, httpx.NewClient())
	shareMemory(later, creds)

	for i, want := range []string{"/audio/2.mp3", "/audio/1.mp3"} {
		address, err = later.Enclosure(ctx, &episodes[i])
		require.NoError(t, err)
		assert.Equal(t, host.server.URL+want+"?sig="+testToken, address)
	}

	image, err := later.Image(ctx, &podcast)
	require.NoError(t, err)
	assert.Equal(t, host.server.URL+"/cover.jpg?sig="+testToken, image)
	assert.Equal(t, 2, host.Requests(), "one fresh fetch gave every address")
}

// TestEnclosureNotInFeed covers an episode its private feed does not list anymore. A restarted
// library, which keeps no address of the feed's audio, does not find it in a fresh fetch, so the
// episode cannot play. It also covers a feed without cover art.
func TestEnclosureNotInFeed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	creds := useMemory(lib)

	podcast, err := lib.Add(ctx, host.QueryURL())
	require.NoError(t, err)

	episodes, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)

	gone := privateFeed[:strings.Index(privateFeed, "<item><title>Bonus One")] + "</channel></rss>"
	host.set(strings.Replace(gone, `<itunes:image href="%[1]s/cover.jpg?sig=%[2]s"/>`, "", 1))

	later := NewLibrary(db, httpx.NewClient())
	shareMemory(later, creds)

	_, err = later.Enclosure(ctx, &episodes[1])
	require.ErrorIs(t, err, ErrNotInFeed)

	image, err := later.Image(ctx, &podcast)
	require.NoError(t, err)
	assert.Empty(t, image)
}

// TestEnclosureFeedDown covers a private feed whose host fails. The library that fetched it keeps
// its episodes' audio addresses and still opens them. A restarted library fails with the fetch,
// whose message does not show the feed's token.
func TestEnclosureFeedDown(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	creds := useMemory(lib)

	podcast, err := lib.Add(ctx, host.QueryURL())
	require.NoError(t, err)

	episodes, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)

	host.fail(http.StatusServiceUnavailable)

	address, err := lib.Enclosure(ctx, &episodes[0])
	require.NoError(t, err)
	assert.Equal(t, host.server.URL+"/audio/2.mp3?sig="+testToken, address)

	later := NewLibrary(db, httpx.NewClient())
	shareMemory(later, creds)

	_, err = later.Enclosure(ctx, &episodes[0])
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNotInFeed)
	assert.NotContains(t, err.Error(), testToken)
}

// TestEnclosureWithoutStore covers a private feed's episode with no secrets store, whose feed
// cannot be fetched.
func TestEnclosureWithoutStore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	useMemory(lib)

	podcast, err := lib.Add(ctx, host.QueryURL())
	require.NoError(t, err)

	episodes, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)

	_, err = NewLibrary(db, httpx.NewClient()).Enclosure(ctx, &episodes[0])
	require.ErrorIs(t, err, private.ErrNoSecrets)

	_, err = NewLibrary(db, httpx.NewClient()).Image(ctx, &podcast)
	require.ErrorIs(t, err, private.ErrNoSecrets)
}
