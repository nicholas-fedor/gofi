// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// fakeHTTP returns an HTTP client for tests that send nothing.
//
// Returns:
//   - *http.Client: the client.
func fakeHTTP() *http.Client {
	return &http.Client{}
}

// TestSummary covers the card's summary of the username and the count of playlists in the Playlists
// view, Likes and Reposts among them. It also covers a store that could not keep a renewed refresh
// token. The summary reports it while the account works on.
func TestSummary(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, creds := connected(t, fake)

	described, err := src.summary(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "nick, 5 playlists", described.String())

	creds.SetDown(true)
	fake.DropAccess()
	src.lists.Forget()

	_, err = src.summary(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SoundCloud: keep the renewed sign-in")

	creds.SetDown(false)
	src.lists.Forget()

	summary, err := src.summary(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 5, summary.Playlists)

	assert.Equal(t, "nick, 1 playlist", card{User: "nick", Playlists: 1}.String())
}

// TestNotes covers the notes holding 20,000 refs beside those listed in the last 11 minutes.
//
// Each ref past that bound drops the ref listed longest ago and keeps every other note. A ref
// listed again, the oldest, or one from the middle, counts as listed last. The order the notes keep
// links every note in the map, read from the oldest and from the newest alike. The clock is the fake
// one of a synctest bubble.
func TestNotes(t *testing.T) {
	t.Parallel()

	ref := func(i int) string { return "soundcloud:tracks:" + strconv.Itoa(i) }

	synctest.Test(t, func(t *testing.T) {
		kept := newNotes()
		for i := range maxNotes {
			kept.keep(ref(i), note{artwork: strconv.Itoa(i), access: catalog.PreviewOnly}, time.Now())
		}

		time.Sleep(noteTTL + time.Second)

		kept.keep(ref(0), note{artwork: "again", access: catalog.PreviewOnly}, time.Now())
		kept.keep(ref(5000), note{artwork: "middle", access: catalog.Unavailable}, time.Now())

		for i, added := range []string{"new-1", "new-2", "new-3"} {
			kept.keep(added, note{artwork: added, access: catalog.Unavailable}, time.Now())

			require.Len(t, kept.byRef, maxNotes)

			_, ok := kept.get(ref(i + 1))
			assert.False(t, ok, "the ref listed longest ago is dropped")
		}

		for want, listed := range map[note]string{
			{artwork: "again", access: catalog.PreviewOnly}:  ref(0),
			{artwork: "middle", access: catalog.Unavailable}: ref(5000),
			{artwork: "4", access: catalog.PreviewOnly}:      ref(4),
			{artwork: "new-3", access: catalog.Unavailable}:  "new-3",
		} {
			found, ok := kept.get(listed)
			assert.True(t, ok, listed)
			assert.Equal(t, want, found, listed)
		}

		forward, backward := noteOrder(kept)
		require.Len(t, forward, maxNotes)
		assert.Equal(t, []string{ref(4), ref(5)}, forward[:2])
		assert.Equal(t, []string{ref(maxNotes - 1), ref(0), ref(5000), "new-1", "new-2", "new-3"}, forward[maxNotes-6:])
		assert.Equal(t, forward, backward, "the order reads the same from either end")

		unknown := slices.DeleteFunc(slices.Clone(forward), func(listed string) bool {
			_, ok := kept.byRef[listed]

			return ok
		})
		assert.Empty(t, unknown, "the order holds only the notes the map holds")
	})
}

// TestNotesOutlastCache covers the notes of a playlist that the source's cache still holds. Its tracks
// keep their availability for as long as it opens from the cache, even when other listings and searches
// name 40,000 more refs. The next listing after that drops every note past the bound at once. The clock
// is the fake one of a synctest bubble.
func TestNotesOutlastCache(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		kept := newNotes()
		kept.keep("cached", note{artwork: "", access: catalog.PreviewOnly}, time.Now())

		for i := range 2 * maxNotes {
			kept.keep(strconv.Itoa(i), note{artwork: "", access: catalog.Available}, time.Now())
		}

		time.Sleep(cache.DefaultTTL)
		kept.keep("during", note{artwork: "", access: catalog.Available}, time.Now())

		found, ok := kept.get("cached")
		assert.True(t, ok, "the cache can still answer with the track")
		assert.Equal(t, catalog.PreviewOnly, found.access)

		time.Sleep(2 * time.Minute)
		kept.keep("after", note{artwork: "", access: catalog.Available}, time.Now())

		_, ok = kept.get("cached")
		assert.False(t, ok)
		assert.Len(t, kept.byRef, maxNotes)
	})
}

// TestNotesOlderListing covers a listing that answers after a newer one, such as one from before a
// refresh. What it says of a track the newer one names is dropped, and the track still counts as listed
// last. A track only the older one names is noted.
func TestNotesOlderListing(t *testing.T) {
	t.Parallel()

	src := &service{known: newNotes(), key: "soundcloud:7"}
	asked := time.Now()

	src.tracksOf([]track{{URN: "soundcloud:tracks:1"}, {URN: "soundcloud:tracks:3"}}, asked.Add(time.Second))
	src.tracksOf([]track{
		{URN: "soundcloud:tracks:1", Access: accessBlocked}, {URN: "soundcloud:tracks:2", Access: accessPreview},
	}, asked)

	assert.Equal(t, catalog.Available, src.Availability("soundcloud:tracks:1"), "the newer listing stands")
	assert.Equal(t, catalog.PreviewOnly, src.Availability("soundcloud:tracks:2"))

	order, _ := noteOrder(src.known)
	assert.Equal(t, []string{"soundcloud:tracks:3", "soundcloud:tracks:1", "soundcloud:tracks:2"}, order)

	src.tracksOf([]track{{URN: "soundcloud:tracks:1", Access: accessBlocked}}, asked.Add(time.Minute))
	assert.Equal(t, catalog.Unavailable, src.Availability("soundcloud:tracks:1"), "a newer listing replaces it")
}

// noteOrder walks the notes' order from the oldest to the newest, and again from the newest to the
// oldest, stopping either walk after one note more than the map holds.
//
// Parameters:
//   - kept: the notes.
//
// Returns:
//   - forward: the refs from the oldest to the newest.
//   - backward: the refs from the newest to the oldest, turned back to the oldest first.
func noteOrder(kept *notes) (forward, backward []string) {
	for held := kept.oldest; held != nil && len(forward) <= len(kept.byRef); held = held.newer {
		forward = append(forward, held.ref)
	}

	for held := kept.newest; held != nil && len(backward) <= len(kept.byRef); held = held.older {
		backward = append(backward, held.ref)
	}

	slices.Reverse(backward)

	return forward, backward
}

// TestConnect covers building the source from the stored sign-in, which sends nothing until its
// first call. It covers a store that is missing a credential, which signing in again fixes, and no
// store at all.
func TestConnect(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	acct := testAccount()

	src, err := connect(t.Context(), signedIn(t, fake), &acct, fake.Client(), "")
	require.NoError(t, err)
	assert.Equal(t, "soundcloud:7", src.key)
	assert.Empty(t, fake.Calls())
	assert.Zero(t, fake.Refreshes())

	_, err = connect(t.Context(), secretstest.NewMemory(), &acct, fake.Client(), "")
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, secrets.ErrNotFound)

	_, err = connect(t.Context(), nil, &acct, fake.Client(), "")
	require.ErrorIs(t, err, secrets.ErrUnavailable)
}

// TestRedirectOf covers the redirect address an account signed in with, and the default for an
// account that records none.
func TestRedirectOf(t *testing.T) {
	t.Parallel()

	acct := testAccount()
	acct.Extra[extraRedirect] = "http://127.0.0.1:9000/callback"
	assert.Equal(t, "http://127.0.0.1:9000/callback", redirectOf(&acct))

	acct.Extra = nil
	assert.Equal(t, auth.RedirectURI, redirectOf(&acct))
	assert.Equal(t, "http://127.0.0.1:8765/callback", auth.RedirectURI)
}
