// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
)

// TestAdd covers subscribing to a podcast:
//   - the feed's title, author and cover art.
//   - its validators, kept for the next fetch.
//   - its episodes with audio, recorded newest first with their dates, lengths, sizes, media
//     types and plain-text descriptions.
func TestAdd(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	feeds := newFeedServer(t, rssFeed)

	_, podcast := addFeed(t, db, feeds)

	assert.Equal(t, "Song Exploder", podcast.Title)
	assert.Equal(t, "Hrishikesh Hirway", podcast.Author)
	assert.Equal(t, "https://cdn.example/cover.jpg", podcast.ImageURL)
	assert.Equal(t, feeds.URL(), podcast.FeedURL)
	assert.Equal(t, `"v1"`, podcast.ETag)
	assert.Equal(t, lastModified, podcast.LastModified)
	assert.Equal(t, 2, podcast.Episodes)
	assert.False(t, podcast.Refreshed.IsZero())

	episodes, err := Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)

	newest, older := episodes[0], episodes[1]

	assert.Equal(t, "Bonobo - Kerala", newest.Title)
	assert.Equal(t, "se-200", newest.GUID)
	assert.Equal(t, time.Date(2026, time.October, 9, 7, 0, 0, 0, time.UTC), newest.Published.UTC())
	assert.Equal(t, 18*time.Minute+30*time.Second, newest.Duration)
	assert.Equal(t, int64(17760000), newest.Size)
	assert.Equal(t, "audio/mpeg", newest.EnclosureType)
	assert.Equal(t, feeds.server.URL+"/audio/200.mp3", newest.EnclosureURL)
	assert.Equal(t, "Simon Green on Kerala. Second & last.", newest.Description)
	assert.Equal(t, "Björk - Hyperballad", older.Title)
	assert.Equal(t, time.Hour+2*time.Minute+3*time.Second, older.Duration)
	assert.Equal(t, "An older episode.", older.Description)
}

// TestAddRefuses covers the feeds a podcast is not added for:
//   - an address that is not http or https.
//   - a feed added already.
//   - a server that refuses it.
//   - a page that is not a feed.
//
// The library adds a podcast for none of them.
func TestAddRefuses(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	feeds := newFeedServer(t, rssFeed)
	lib, _ := addFeed(t, db, feeds)

	_, err := lib.Add(t.Context(), "ftp://example.com/feed.xml")
	require.ErrorIs(t, err, feed.ErrBadURL)

	_, err = lib.Add(t.Context(), feeds.URL())
	require.ErrorIs(t, err, ErrExists)

	refused := newFeedServer(t, rssFeed)
	refused.fail(http.StatusForbidden)

	_, err = lib.Add(t.Context(), refused.URL())
	require.ErrorIs(t, err, feed.ErrFeedRefused)
	assert.Contains(t, err.Error(), "HTTP 403")

	page := newFeedServer(t, "<html><body>Not a feed</body></html>")

	_, err = lib.Add(t.Context(), page.URL())
	require.ErrorIs(t, err, feed.ErrNotFeed)

	all, err := List(t.Context(), db)
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// TestAddRedacts covers a feed whose address includes a token. When the fetch cannot connect, its
// error leaves the token out.
func TestAddRedacts(t *testing.T) {
	t.Parallel()

	lib := NewLibrary(newStore(t), httpx.NewClient())
	useMemory(lib)

	_, err := lib.Add(t.Context(), "http://127.0.0.1:1/feed.xml?token="+testToken)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
}

// TestRefreshConditional covers refreshing a feed that has not changed:
//   - the request sends the validators back.
//   - the server answers 304.
//   - nothing changes but the refresh time.
//   - no episode is added.
func TestRefreshConditional(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	feeds := newFeedServer(t, rssFeed)
	lib, podcast := addFeed(t, db, feeds)

	later := podcast.Refreshed.Add(time.Hour)
	lib.now = func() time.Time { return later }

	results, err := lib.Refresh(t.Context(), "song exploder")
	require.NoError(t, err)
	require.Len(t, results, 1)

	require.NoError(t, results[0].Err)
	assert.False(t, results[0].Changed)
	assert.Zero(t, results[0].New)
	assert.Equal(t, later.Unix(), results[0].Podcast.Refreshed.Unix())

	requests, conditional := feeds.counts()
	assert.Equal(t, 2, requests)
	assert.Equal(t, 1, conditional)
}

// TestRefreshChanged covers refreshing a feed that changed:
//   - a new episode is added.
//   - an episode still listed keeps how far the user played it.
//   - an episode that left the feed stays.
//   - the new validators are kept.
func TestRefreshChanged(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	feeds := newFeedServer(t, rssWith("Show", "Two=g2", "One=g1"))
	lib, podcast := addFeed(t, db, feeds)

	episodes, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)
	require.NoError(t, SetPosition(ctx, db, episodes[0].ID, 90*time.Second))

	feeds.set(rssWith("Show renamed", "Three=g3", "Two (remastered)=g2"), `"v2"`)

	results, err := lib.Refresh(ctx, "")
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.True(t, results[0].Changed)
	assert.Equal(t, 1, results[0].New)
	assert.Equal(t, "Show renamed", results[0].Podcast.Title)
	assert.Equal(t, `"v2"`, results[0].Podcast.ETag)

	episodes, err = Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 3, "the episode that left the feed stays")

	idx := slices.IndexFunc(episodes, func(e Episode) bool { return e.GUID == "g2" })
	require.GreaterOrEqual(t, idx, 0)

	two := episodes[idx]
	assert.Equal(t, "Two (remastered)", two.Title)
	assert.Equal(t, 90*time.Second, two.Position, "a refresh keeps how far the episode played")
}

// TestRefreshFails covers a refresh whose server refuses the feed. The failure is reported for
// that podcast. It also covers a name no podcast has, which is refused.
func TestRefreshFails(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	feeds := newFeedServer(t, rssFeed)
	lib, _ := addFeed(t, db, feeds)

	feeds.fail(http.StatusInternalServerError)

	results, err := lib.Refresh(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, feed.ErrFeedRefused)
	assert.Equal(t, "Song Exploder", results[0].Podcast.Title)

	_, err = lib.Refresh(t.Context(), "Nothing like it")
	require.ErrorIs(t, err, ErrNoPodcast)
}

// TestLibraryRemove covers unsubscribing: the podcast and its episodes go.
func TestLibraryRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	lib, podcast := addFeed(t, db, newFeedServer(t, rssFeed))

	removed, err := lib.Remove(ctx, "Exploder")
	require.NoError(t, err)
	assert.Equal(t, podcast.ID, removed.ID)

	episodes, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	assert.Empty(t, episodes, "the episodes go with their podcast")

	_, err = lib.Remove(ctx, "Exploder")
	require.ErrorIs(t, err, ErrNoPodcast)
}

// TestHostOf covers titling a podcast whose feed gives no title by its host.
func TestHostOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "feeds.example", hostOf("https://feeds.example/show.xml"))
	assert.Equal(t, "not a url", hostOf("not a url"))

	db := newStore(t)
	feeds := newFeedServer(t, rssWith("", "One=g1"))
	_, podcast := addFeed(t, db, feeds)

	assert.Equal(t, feeds.server.Listener.Addr().String(), podcast.Title)
}

// TestSaveKeepsNewest covers a feed with more episodes than a podcast keeps:
//   - the newest are kept.
//   - the added count counts them.
//   - an older episode the user started stays.
func TestSaveKeepsNewest(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	lib, podcast := addFeed(t, db, newFeedServer(t, rssFeed))

	var started int

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE episodes SET position_ms = 1000 WHERE podcast_id = ?", podcast.ID)
		if err != nil {
			return err
		}

		return tx.QueryRowContext(ctx, "SELECT count(*) FROM episodes WHERE podcast_id = ?", podcast.ID).
			Scan(&started)
	}))
	require.Positive(t, started)

	got := &feed.Feed{Title: "Big", Author: "", Image: "", Items: nil}
	base := time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)

	for i := range maxEpisodes + 10 {
		got.Items = append(got.Items, feed.Item{
			GUID: fmt.Sprintf("big-%d", i), Title: fmt.Sprintf("Episode %d", i),
			Published: base.Add(time.Duration(i) * time.Hour), EnclosureURL: fmt.Sprintf("https://example.com/%d.mp3", i),
		})
	}

	var added int

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		var err error

		added, err = lib.save(ctx, tx, podcast.ID, got, feed.Validators{}, "")

		return err
	}))
	assert.Equal(t, maxEpisodes, added)

	var kept, oldest int

	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT count(*), min(CASE WHEN guid LIKE 'big-%' THEN CAST(substr(guid, 5) AS INTEGER) END) FROM episodes "+
			"WHERE podcast_id = ?", podcast.ID).Scan(&kept, &oldest))
	assert.Equal(t, maxEpisodes+started, kept, "the newest and the started ones")
	assert.Equal(t, 10, oldest, "the oldest new episodes are dropped")
}
