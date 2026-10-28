// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
)

// TestClientPodcasts covers podcast.add, podcast.import, podcast.refresh and podcast.remove
// crossing the socket: what the client sends reaches the keeper as it was sent, the results
// come back without any feed's address, and a refusal is the client's mistake with the keeper's
// own message.
func TestClientPodcasts(t *testing.T) {
	t.Parallel()

	client, _, keeper := newPodcastClient(t)
	ctx := t.Context()
	added := podcasts.Podcast{
		ID: 3, Title: "Song Exploder", Author: "Hrishikesh Hirway", Episodes: 200,
		FeedURL: "https://feeds.example/se.xml",
	}
	feeds := []feed.Outline{{Title: "A", URL: "https://feeds.example/a"}, {Title: "", URL: "https://b.example/"}}

	keeper.EXPECT().Add(mock.Anything, "https://feeds.example/se.xml").Return(added, nil).Once()
	keeper.EXPECT().Add(mock.Anything, "https://feeds.example/se.xml").Return(podcasts.Podcast{},
		fmt.Errorf("add podcast: %w", podcasts.ErrExists)).Once()
	keeper.EXPECT().Import(mock.Anything, feeds).Return(podcasts.Tally{
		Failed: []error{fmt.Errorf("b.example/: %w", feed.ErrFeedRefused)}, Added: 1, Skipped: 0,
	}).Once()
	keeper.EXPECT().Refresh(mock.Anything, "").Return([]podcasts.Refreshed{
		{Err: nil, Podcast: added, New: 2, Changed: true},
		{Err: feed.ErrFeedRefused, Podcast: podcasts.Podcast{Title: "Gone"}, New: 0, Changed: false},
	}, nil).Once()
	keeper.EXPECT().Refresh(mock.Anything, "x").Return(nil, podcasts.ErrAmbiguous).Once()
	keeper.EXPECT().Remove(mock.Anything, "Song").Return(added, nil).Once()

	podcast, err := client.AddPodcast(ctx, "https://feeds.example/se.xml")
	require.NoError(t, err)
	assert.Equal(t, "Song Exploder", podcast.Title)
	assert.Equal(t, "Hrishikesh Hirway", podcast.Author)
	assert.Equal(t, 200, podcast.Episodes)
	assert.Empty(t, podcast.FeedURL, "the feed's address does not come back")

	_, err = client.AddPodcast(ctx, "https://feeds.example/se.xml")
	assert.Equal(t, &Error{Message: "add podcast: that podcast is already added", Code: CodeInvalidParams}, err)

	tally, err := client.ImportPodcasts(ctx, feeds)
	require.NoError(t, err)
	assert.Equal(t, 1, tally.Added)
	require.Len(t, tally.Failed, 1)
	assert.Equal(t, "b.example/: the server refused the feed", tally.Failed[0].Error())

	refreshed, err := client.RefreshPodcasts(ctx, "")
	require.NoError(t, err)
	require.Len(t, refreshed, 2)
	assert.Equal(t, 2, refreshed[0].New)
	assert.True(t, refreshed[0].Changed)
	require.NoError(t, refreshed[0].Err)
	assert.Equal(t, "Gone", refreshed[1].Podcast.Title)
	require.EqualError(t, refreshed[1].Err, "the server refused the feed")

	_, err = client.RefreshPodcasts(ctx, "x")
	assert.Equal(t, &Error{Message: "more than one matches", Code: CodeInvalidParams}, err)

	removed, err := client.RemovePodcast(ctx, "Song")
	require.NoError(t, err)
	assert.Equal(t, "Song Exploder", removed.Title)
}

// TestClientRefusesPrivate covers the client with a private feed, whose address carries
// credentials: an add and an import of a list with one are refused before anything is sent, so
// the keeper hears of neither, and a name that is such an address is sent without them.
func TestClientRefusesPrivate(t *testing.T) {
	t.Parallel()

	client, _, keeper := newPodcastClient(t)
	ctx := t.Context()
	private := "https://www.patreon.com/rss/show?auth=" + privateToken

	_, err := client.AddPodcast(ctx, private)
	require.ErrorIs(t, err, ErrPrivateFeed)

	_, err = client.AddPodcast(ctx, "https://member:"+privateToken+"@feeds.example/show.xml")
	require.ErrorIs(t, err, ErrPrivateFeed)

	_, err = client.ImportPodcasts(ctx, []feed.Outline{
		{Title: "Public", URL: "https://feeds.example/a"}, {Title: "Private", URL: private},
	})
	require.ErrorIs(t, err, ErrPrivateFeed)
	assert.NotContains(t, err.Error(), privateToken)

	keeper.EXPECT().Remove(mock.Anything, mock.MatchedBy(func(name string) bool {
		return !strings.Contains(name, privateToken) && strings.HasPrefix(name, "https://www.patreon.com/rss/show#")
	})).Return(podcasts.Podcast{Title: "Show"}, nil).Once()

	_, err = client.RemovePodcast(ctx, private)
	require.NoError(t, err)
}

// TestClientPodcastsFail covers the client side of a podcast call that cannot reach the
// instance.
func TestClientPodcastsFail(t *testing.T) {
	t.Parallel()

	client, _, _ := newPodcastClient(t)
	require.NoError(t, client.Close())

	_, err := client.AddPodcast(t.Context(), "https://feeds.example/a")
	require.Error(t, err)

	_, err = client.ImportPodcasts(t.Context(), nil)
	require.Error(t, err)

	_, err = client.RefreshPodcasts(t.Context(), "")
	require.Error(t, err)

	_, err = client.RemovePodcast(t.Context(), "a")
	require.Error(t, err)

	err = playError(t.Context(), client, "a", "")
	require.Error(t, err)
}
