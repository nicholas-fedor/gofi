// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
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
}

// TestEnclosurePrivate covers a private feed's episodes, whose audio addresses are found by their
// GUIDs:
//   - the fetch that adds the podcast gives them to its library.
//   - another library fetches the whole feed once for the first of them. It finds the next in
//     memory, even one without a GUID of its own.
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

	assert.Equal(t, 2, host.Requests(), "one fresh fetch gave every address")
}

// TestEnclosureNotInFeed covers an episode its private feed does not list anymore.
//
// A restarted library keeps no address of the feed's audio and does not find one in a fresh fetch,
// so the episode cannot play.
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
	host.set(gone)

	later := NewLibrary(db, httpx.NewClient())
	shareMemory(later, creds)

	_, err = later.Enclosure(ctx, &episodes[1])
	require.ErrorIs(t, err, ErrNotInFeed)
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
}

// TestItem covers the queue item of an episode:
//   - the podcast source, with the episode's ID as its ref, never an address.
//   - the podcast as its album and the author as its artist.
//   - its year and length.
//   - its codec, from the enclosure's media type.
//   - its podcast's cover, unless it has an image of its own or the podcast is private.
func TestItem(t *testing.T) {
	t.Parallel()

	podcast := Podcast{ID: 4, Title: "Song Exploder", Author: "Hrishikesh Hirway"}
	episode := Episode{
		ID: 17, Title: "Bonobo - Kerala", EnclosureURL: "https://cdn.example/a.mp3?token=x", EnclosureType: "audio/mpeg",
		Published: time.Date(2026, time.October, 9, 0, 0, 0, 0, time.UTC), Duration: 18 * time.Minute,
	}

	item := episodeItem(&podcast, &episode)

	assert.Equal(t, queue.Item{
		Source: source.PodcastKey, Ref: "17", Title: "Bonobo - Kerala", Artist: "Hrishikesh Hirway", Album: "Song Exploder",
		AlbumRef: "4", Format: audio.Format{Codec: "MP3"}, Year: 2026, Duration: 18 * time.Minute,
	}, item)

	unknown := episodeItem(&podcast, &Episode{ID: 18, Title: "Untyped"})
	assert.Empty(t, unknown.Format.Codec)
	assert.Zero(t, unknown.Year)

	pictured := episodeItem(&podcast, &Episode{ID: 19, ImageURL: "https://cdn.example/19.jpg?token=x"})
	assert.Equal(t, "4/19", pictured.AlbumRef)

	hidden := episodeItem(&Podcast{ID: 4, Private: true}, &Episode{ID: 20})
	assert.Equal(t, "4/20", hidden.AlbumRef)
}

// TestParseRef covers reading the ID in a ref, and refusing a ref that holds none.
func TestParseRef(t *testing.T) {
	t.Parallel()

	id, err := ParseRef(idRef(42))
	require.NoError(t, err)
	assert.Equal(t, int64(42), id)

	for _, bad := range []string{"", "0", "-3", "https://cdn.example/a.mp3", "4x"} {
		_, err = ParseRef(bad)
		require.ErrorIs(t, err, ErrBadRef, bad)
	}
}

// TestResumeAt covers where items resume. An episode stopped partway through resumes where it
// stopped. These start from their start:
//   - an episode never started.
//   - an episode finished.
//   - an episode that is gone.
//   - a ref that is not an episode's ID.
//   - an item of another source.
func TestResumeAt(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	lib, podcast := addFeed(t, db, newFeedServer(t, rssWith("Show", "One=g1")))

	episodes, err := Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	item, id := episodeItem(&podcast, &episodes[0]), episodes[0].ID

	at, ok := lib.ResumeAt(t.Context(), &item)
	assert.False(t, ok, "an episode never started")
	assert.Zero(t, at)

	require.NoError(t, SetPosition(t.Context(), db, id, 95*time.Second))

	at, ok = lib.ResumeAt(t.Context(), &item)
	assert.True(t, ok)
	assert.Equal(t, 95*time.Second, at, "an episode stopped partway through")

	require.NoError(t, MarkFinished(t.Context(), db, id))

	_, ok = lib.ResumeAt(t.Context(), &item)
	assert.False(t, ok, "a finished episode")

	// others lists items that start from their start whatever was saved.
	others := []queue.Item{
		{Source: source.PodcastKey, Ref: idRef(id + 100), Title: "Gone"},
		{Source: source.PodcastKey, Ref: "not-an-id", Title: "Bad"},
		{Source: "local", Ref: item.Ref, Title: "Song"},
	}

	require.NoError(t, SetPosition(t.Context(), db, id, time.Minute))

	for i := range others {
		_, ok = lib.ResumeAt(t.Context(), &others[i])
		assert.False(t, ok, others[i].Title)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, ok = lib.ResumeAt(ctx, &item)
	assert.False(t, ok, "an episode whose progress cannot be read")
}

// TestImagePublic covers the images of a public feed's episodes, which the rows keep. An episode has
// its own image or the podcast's cover, and an episode that is gone has the cover.
func TestImagePublic(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	lib, podcast := addFeed(t, db, newFeedServer(t, `<rss version="2.0"
		xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Show</title>
		<itunes:image href="https://cdn.example/cover.jpg"/>
		<item><title>Pictured</title><guid>1</guid><itunes:image href="https://cdn.example/1.jpg"/>
			<enclosure url="https://cdn.example/1.mp3" type="audio/mpeg"/></item>
		<item><title>Plain</title><guid>2</guid>
			<enclosure url="https://cdn.example/2.mp3" type="audio/mpeg"/></item></channel></rss>`))

	episodes, err := Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)

	want := map[string]string{"Pictured": "https://cdn.example/1.jpg", "Plain": "https://cdn.example/cover.jpg"}

	for i := range episodes {
		address, shown, imageErr := lib.Image(t.Context(), episodeItem(&podcast, &episodes[i]).AlbumRef)
		require.NoError(t, imageErr)
		assert.Equal(t, want[episodes[i].Title], address)
		assert.Equal(t, podcast.ID, shown.ID)
	}

	address, _, err := lib.Image(t.Context(), idRef(podcast.ID)+"/9999")
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.example/cover.jpg", address, "the episode is gone")

	for ref, wantErr := range map[string]error{"": ErrBadRef, "x": ErrBadRef, "1/x": ErrBadRef, "9999": ErrNoPodcast} {
		_, _, err = lib.Image(t.Context(), ref)
		require.ErrorIs(t, err, wantErr, ref)
	}
}

// TestImagePrivate covers the images of a private feed's episodes. No row keeps an address, and a
// library that has not fetched the feed fetches it once to find them.
func TestImagePrivate(t *testing.T) {
	t.Parallel()

	db, host := newStore(t), newPrivateHost(t)
	adder := NewLibrary(db, httpx.NewClient())
	creds := useMemory(adder)

	podcast, err := adder.AddPrivate(t.Context(), host.QueryURL())
	require.NoError(t, err)
	assert.False(t, rowsHold(t, db, testToken))

	lib := NewLibrary(db, httpx.NewClient())
	shareMemory(lib, creds)

	added := host.Requests()

	episodes, err := Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)

	want := map[string]string{"Bonus Two": "/bonus.jpg?sig=", "Bonus One": "/cover.jpg?sig="}

	for i := range episodes {
		assert.Empty(t, episodes[i].ImageURL)

		address, _, imageErr := lib.Image(t.Context(), episodeItem(&podcast, &episodes[i]).AlbumRef)
		require.NoError(t, imageErr)
		assert.Equal(t, host.server.URL+want[episodes[i].Title]+testToken, address)
	}

	assert.Equal(t, added+1, host.Requests(), "one fetch found both")

	bare := NewLibrary(db, httpx.NewClient())

	_, _, err = bare.Image(t.Context(), idRef(podcast.ID))
	require.ErrorIs(t, err, private.ErrNoSecrets)
}
