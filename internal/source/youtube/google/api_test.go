// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// TestChannel covers the name and the liked videos of the account's channel, and an account with no
// channel, which has neither. Every call is sent to the Data API's host.
func TestChannel(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick"})

	channel, err := newTestClient(fake).Session(&oauth.MemoryKeeper{}, refreshOnly()).Channel(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Channel{Title: "nick", Likes: googletest.LikedVideos}, channel)
	assert.Contains(t, fake.Hosts(), "www.googleapis.com")

	empty := googletest.New(t, &googletest.Options{})

	channel, err = newTestClient(empty).Session(&oauth.MemoryKeeper{}, refreshOnly()).Channel(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Channel{Title: "", Likes: ""}, channel)
}

// TestPlaylistsWithoutChannel covers an account without a YouTube channel. The API refuses its own
// playlists to list, and it has none, so the page is empty.
func TestPlaylistsWithoutChannel(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Playlists: 3})

	page, err := newTestClient(fake).Session(&oauth.MemoryKeeper{}, refreshOnly()).Playlists(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, PlaylistPage{Next: "", Items: nil}, page)
}

// TestPlaylistsPaging covers the account's playlists, 50 to a page, and the liked playlists read by
// ID, without LM when the API does not have it.
func TestPlaylistsPaging(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 120, Items: 7})
	session := newTestClient(fake).Session(&oauth.MemoryKeeper{}, refreshOnly())
	ctx := t.Context()

	var (
		all   []Playlist
		token string
		pages int
	)

	for {
		page, err := session.Playlists(ctx, token)
		require.NoError(t, err)

		all = append(all, page.Items...)
		pages++

		if page.Next == "" {
			break
		}

		token = page.Next
	}

	assert.Equal(t, 3, pages)
	require.Len(t, all, 120)
	assert.Equal(t, googletest.PlaylistID(0), all[0].ID)
	assert.Equal(t, googletest.PlaylistID(119), all[119].ID)
	assert.Equal(t, "nick", all[0].Owner)
	assert.Equal(t, 7, all[0].Count)
	require.Len(t, all[0].Thumbnails, 3)
	assert.Equal(t, 480, all[0].Thumbnails[2].Width, "the largest image comes last")

	liked, err := session.PlaylistsByID(ctx, googletest.LikedMusic, googletest.LikedVideos)
	require.NoError(t, err)
	require.Len(t, liked, 2)
	assert.Equal(t, googletest.LikedMusic, liked[0].ID)

	fake.Change(func(opts *googletest.Options) { opts.NoLikedMusic = true })

	liked, err = session.PlaylistsByID(ctx, googletest.LikedMusic, googletest.LikedVideos)
	require.NoError(t, err)
	require.Len(t, liked, 1)
	assert.Equal(t, googletest.LikedVideos, liked[0].ID)

	none, err := session.PlaylistsByID(ctx)
	require.NoError(t, err)
	assert.Empty(t, none)
}

// TestAPIFailures covers a project without the Data API enabled and one over its quota, which
// neither need signing in again.
func TestAPIFailures(t *testing.T) {
	t.Parallel()

	// cases lists each failure and the error it gives.
	cases := []struct {
		name string
		opts googletest.Options
		want error
	}{
		{name: "disabled", opts: googletest.Options{Disabled: true}, want: errAPIDisabled},
		{name: "quota", opts: googletest.Options{Quota: true}, want: errQuota},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			session := newTestClient(googletest.New(t, &tc.opts)).Session(&oauth.MemoryKeeper{}, refreshOnly())

			_, err := session.Playlists(t.Context(), "")
			require.ErrorIs(t, err, tc.want)
			require.NotErrorIs(t, err, ErrSignedOut)

			_, err = session.PlaylistsByID(t.Context(), googletest.LikedMusic)
			require.ErrorIs(t, err, tc.want)

			_, err = session.Items(t.Context(), googletest.LikedVideos, "")
			require.ErrorIs(t, err, tc.want)

			_, err = session.Durations(t.Context(), []string{googletest.VideoID(1, 1)})
			require.ErrorIs(t, err, tc.want)

			_, err = session.Channel(t.Context())
			require.ErrorIs(t, err, tc.want)
		})
	}
}
