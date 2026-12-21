// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// rpcRig is a running gofi's podcast methods over a real socket. It holds the library they keep
// and the player a play drives.
type rpcRig struct {
	// lib is the running gofi's podcasts.
	lib *Library
	// db is the library's database.
	db *store.Store
	// remote reaches them over the socket.
	remote Remote
	// player plays an episode.
	player *mocks.MockPlayer
}

// errRefused is a failure of the instance.
var errRefused = errors.New("refused")

// newRPCRig serves the podcast methods of a fresh library on a socket until the test ends, and
// returns a client of them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rpcRig: the rig.
func newRPCRig(t *testing.T) *rpcRig {
	t.Helper()

	db := newStore(t)
	rig := &rpcRig{lib: NewLibrary(db, httpx.NewClient()), db: db, player: mocks.NewMockPlayer(t)}

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, rig.lib, rig.player)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	rig.remote = Remote{Client: client}

	return rig
}

// refusalOf returns the refusal a call came back with, failing the test for any other failure.
//
// Parameters:
//   - t: the test.
//   - err: the call's failure.
//
// Returns:
//   - *ipc.Error: the refusal.
func refusalOf(t *testing.T, err error) *ipc.Error {
	t.Helper()

	refused, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok, "%v is no refusal of the running gofi", err)
	assert.Equal(t, ipc.CodeInvalidParams, refused.Code)

	return refused
}

// TestServeRemote covers podcast.add, podcast.import, podcast.refresh, and podcast.remove crossing
// the socket:
//   - the library receives what the client sends.
//   - the results come back without any feed's address.
//   - a feed added already and a name nothing matches are refusals with the library's own
//     message.
//   - an import lists each feed that failed.
func TestServeRemote(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)
	show := newFeedServer(t, rssWith("Song Exploder", "Kerala=k", "Teardrop=t"))
	other := newFeedServer(t, rssWith("Other", "One=o"))
	gone := newFeedServer(t, rssWith("Gone", "Two=g"))
	gone.fail(http.StatusGone)

	podcast, err := rig.remote.Add(ctx, show.URL())
	require.NoError(t, err)
	assert.Equal(t, "Song Exploder", podcast.Title)
	assert.Equal(t, 2, podcast.Episodes)
	assert.Empty(t, podcast.FeedURL, "the feed's address does not come back")

	_, err = rig.remote.Add(ctx, show.URL())
	assert.Equal(t, ErrExists.Error(), refusalOf(t, err).Message)

	tally, err := rig.remote.Import(ctx, []feed.Outline{
		{Title: "Song Exploder", URL: show.URL()},
		{Title: "Other", URL: other.URL()},
		{Title: "Gone", URL: gone.URL()},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, tally.Added)
	assert.Equal(t, 1, tally.Skipped)
	require.Len(t, tally.Failed, 1)
	assert.Contains(t, tally.Failed[0].Error(), feed.ErrFeedRefused.Error())

	refreshed, err := rig.remote.Refresh(ctx, "")
	require.NoError(t, err)
	require.Len(t, refreshed, 2)
	assert.Equal(t, "Other", refreshed[0].Podcast.Title)
	require.NoError(t, refreshed[0].Err)

	_, err = rig.remote.Refresh(ctx, "nope")
	assert.Contains(t, refusalOf(t, err).Message, ErrNoPodcast.Error())

	removed, err := rig.remote.Remove(ctx, "Song")
	require.NoError(t, err)
	assert.Equal(t, "Song Exploder", removed.Title)

	_, err = rig.remote.Remove(ctx, "Song")
	assert.Contains(t, refusalOf(t, err).Message, ErrNoPodcast.Error())

	all, err := List(ctx, rig.db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "Other", all[0].Title)
}

// TestRemoteRefusesPrivate covers the client with a private feed.
//
// Its address has credentials in it. An add, a private add, and an import of a list with one are
// refused before anything is sent, and the library keeps none. A name that is such an address is
// sent without the credentials.
func TestRemoteRefusesPrivate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)
	privateURL := "https://www.patreon.com/rss/show?auth=" + testToken

	_, err := rig.remote.Add(ctx, privateURL)
	require.ErrorIs(t, err, private.ErrPrivateFeed)

	_, err = rig.remote.Add(ctx, "https://member:"+testToken+"@feeds.example/show.xml")
	require.ErrorIs(t, err, private.ErrPrivateFeed)

	_, err = rig.remote.AddPrivate(ctx, "https://feeds.example/p/"+testToken+"/feed.xml")
	require.ErrorIs(t, err, private.ErrPrivateFeed)

	_, err = rig.remote.Import(ctx, []feed.Outline{
		{Title: "Public", URL: "https://feeds.example/a"}, {Title: "Private", URL: privateURL},
	})
	require.ErrorIs(t, err, private.ErrPrivateFeed)
	assert.NotContains(t, err.Error(), testToken)

	_, err = rig.remote.Remove(ctx, privateURL)
	assert.NotContains(t, refusalOf(t, err).Message, testToken, "the name went without its token")

	all, err := List(ctx, rig.db)
	require.NoError(t, err)
	assert.Empty(t, all, "the running gofi heard of none of them")
}

// TestServeRefusesPrivate covers a private feed's address that the socket receives from a client
// that sends it anyway.
//
// An add with credentials in the query string or the user info is refused as the caller's mistake,
// and so is an import of a list with one. The refusal does not repeat the address, and the library
// keeps none of them.
func TestServeRefusesPrivate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)
	public := newFeedServer(t, rssWith("Public", "One=o"))

	for _, address := range []string{
		"https://p.example/rss?auth=" + testToken, "https://u:" + testToken + "@p.example/rss",
	} {
		_, err := ipc.Call(ctx, rig.remote.Client, addMethod, urlParams{URL: address})
		refused := refusalOf(t, err)
		assert.Equal(t, private.ErrPrivateFeed.Error(), refused.Message)
		assert.NotContains(t, refused.Message, testToken)
	}

	_, err := ipc.Call(ctx, rig.remote.Client, importMethod, importParams{Feeds: []listedFeed{
		{Title: "Public", URL: public.URL()}, {Title: "P", URL: "https://p.example/rss?auth=" + testToken},
	}})
	assert.Equal(t, private.ErrPrivateFeed.Error(), refusalOf(t, err).Message)

	all, err := List(ctx, rig.db)
	require.NoError(t, err)
	assert.Empty(t, all, "a list with a private feed adds none of its feeds")
}

// TestServePlay covers podcast.play:
//   - the episode the library picks replaces the queue as an item that names it by its ID.
//   - the reply names it and where it resumed.
//   - a name nothing matches is a refusal.
//   - the player's failure is the running gofi's.
func TestServePlay(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)
	show := newFeedServer(t, rssWith("Song Exploder", "Kerala=k"))

	podcast, err := rig.lib.Add(ctx, show.URL())
	require.NoError(t, err)

	episodes, err := Episodes(ctx, rig.db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	item := episodeItem(&podcast, &episodes[0])

	rig.player.EXPECT().Play(mock.Anything, []queue.Item{item}, 0).Return(openedAt(&item, 0), nil).Once()

	played, err := rig.remote.Play(ctx, "exploder", "")
	require.NoError(t, err)
	assert.Equal(t, Played{Title: "Kerala", Podcast: "Song Exploder", Resumed: 0}, played)

	_, err = rig.remote.Play(ctx, "nope", "")
	assert.Contains(t, refusalOf(t, err).Message, ErrNoPodcast.Error())

	rig.player.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(playback.State{},
		fmt.Errorf("play: %w", errRefused)).Once()

	_, err = rig.remote.Play(ctx, "exploder", "")
	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "play: refused", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
}

// TestRemoteFails covers a client that cannot connect to the running gofi, whose every call fails.
func TestRemoteFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)
	require.NoError(t, rig.remote.Client.Close())

	_, err := rig.remote.Add(ctx, "https://feeds.example/a")
	require.Error(t, err)

	_, err = rig.remote.Import(ctx, nil)
	require.Error(t, err)

	_, err = rig.remote.Refresh(ctx, "")
	require.Error(t, err)

	_, err = rig.remote.Remove(ctx, "a")
	require.Error(t, err)

	_, err = rig.remote.Play(ctx, "a", "")
	require.Error(t, err)
}

// openedAt returns the state a play's open ends in when it shows item playing at position.
//
// Parameters:
//   - item: the item playing.
//   - position: where it plays.
//
// Returns:
//   - playback.State: the state.
func openedAt(item *queue.Item, position time.Duration) playback.State {
	return playback.State{
		Queue: []queue.Entry{{Item: *item, ID: 1}}, Current: 1, Position: position, Status: playback.StatusPlaying,
	}
}

// TestResumedAt covers where a play reports an episode resumed. It is where its open ended, once
// that is at or past where the user stopped it. It is the start for these:
//   - an episode never started.
//   - an episode finished.
//   - an episode that could not start partway through.
//   - an episode another command replaced before it opened.
func TestResumedAt(t *testing.T) {
	t.Parallel()

	podcast := Podcast{ID: 3, Title: "Song Exploder"}
	other := queue.Item{Source: source.LocalKey, Ref: "/music/a.flac", Title: "Angel"}

	tests := []struct {
		// name names the case.
		name string
		// episode is the episode played.
		episode Episode
		// playing is what the open ended playing, or nil for the episode.
		playing *queue.Item
		// position is where the open ended.
		position time.Duration
		// want is where the play reports it resumed.
		want time.Duration
	}{
		{
			name: "stopped partway", episode: Episode{ID: 17, Title: "Kerala", Position: 95 * time.Second},
			position: 95 * time.Second, want: 95 * time.Second,
		},
		{name: "never started", episode: Episode{ID: 1, Title: "Fresh"}, position: 3 * time.Millisecond},
		{
			name: "finished", episode: Episode{ID: 2, Title: "Done", Position: time.Minute, Finished: true},
			position: 0,
		},
		{name: "cannot start partway", episode: Episode{ID: 4, Title: "M4A", Position: time.Minute}, position: 0},
		{
			name: "replaced", episode: Episode{ID: 5, Title: "Gone", Position: time.Minute}, playing: &other,
			position: 2 * time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			item := episodeItem(&podcast, &tt.episode)

			playing := &item
			if tt.playing != nil {
				playing = tt.playing
			}

			st := openedAt(playing, tt.position)
			assert.Equal(t, tt.want, resumedAt(&st, &tt.episode))
		})
	}

	idle := playback.State{Current: 0}
	assert.Zero(t, resumedAt(&idle, &Episode{ID: 9, Position: time.Minute}), "nothing opened")
}
