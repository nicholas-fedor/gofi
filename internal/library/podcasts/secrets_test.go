// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	secretsmocks "github.com/nicholas-fedor/gofi/internal/secrets/mocks"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// writingStore is an in-memory secrets store whose Set writes to the database first.
type writingStore struct {
	*secretstest.Memory

	// db is the database Set writes to.
	db *store.Store
}

// secretsLimit is the longest address gofi keeps for a private feed, in bytes.
const secretsLimit = 2560

// errStoreBroken is the failure of a secrets store that cannot keep an item.
var errStoreBroken = errors.New("store broken")

// errLockedStore is the failure of a secrets store that cannot be opened now.
var errLockedStore = errors.New("store locked")

// TestAddPrivate covers subscribing to a private podcast. Its token is in the query string or the
// user info, which Add tells by itself, or in the path, which AddPrivate is told of. It covers:
//   - the full address is one item of the secrets store.
//   - the row keeps the address shown, without the addresses of the cover art and the audio.
//   - a GUID that is an address is kept as a hash.
//   - no row holds the token.
//   - adding the same feed again is refused without fetching it.
func TestAddPrivate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// address returns the feed's address on the host.
		address func(host *privateHost) string
		// add adds the feed.
		add func(lib *Library, ctx context.Context, rawURL string) (Podcast, error)
		// shown is what the row shows of the address, after the host.
		shown string
	}{
		{name: "query", address: (*privateHost).QueryURL, add: (*Library).Add, shown: "/feed.xml"},
		{name: "user info", address: (*privateHost).AuthURL, add: (*Library).Add, shown: "/auth.xml"},
		{name: "path", address: (*privateHost).PathURL, add: (*Library).AddPrivate, shown: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			db, host := newStore(t), newPrivateHost(t)
			lib := NewLibrary(db, httpx.NewClient())
			creds := useMemory(lib)

			podcast, err := tt.add(lib, ctx, tt.address(host))
			require.NoError(t, err)

			assert.True(t, podcast.Private)
			assert.Equal(t, "Members Only", podcast.Title)
			assert.Equal(t, 2, podcast.Episodes)
			assert.Equal(t, host.server.URL+tt.shown, private.Shown(podcast.FeedURL))
			assert.Empty(t, podcast.ImageURL)
			assert.Equal(t, map[string]secrets.Secret{private.FeedItem(podcast.ID): secrets.New(tt.address(host))},
				creds.Items())

			episodes, err := Episodes(ctx, db, podcast.ID, 0)
			require.NoError(t, err)
			require.Len(t, episodes, 2)
			assert.Equal(t, "mo-2", episodes[0].GUID)
			assert.Regexp(t, `^sha256:[0-9a-f]{32}$`, episodes[1].GUID, "the address it had as its GUID is hashed")

			for _, episode := range episodes {
				assert.Empty(t, episode.EnclosureURL)
				assert.Equal(t, "audio/mpeg", episode.EnclosureType)
			}

			assert.False(t, rowsHold(t, db, testToken), "no row holds the token")

			_, err = tt.add(lib, ctx, tt.address(host))
			require.ErrorIs(t, err, ErrExists)
			assert.Equal(t, 1, host.Requests(), "a feed added already is not fetched")
		})
	}
}

// TestAddPrivateFailsClosed covers a private feed with no secrets store to keep its address. A
// library without one, a store that does not open, and one that is down all refuse the feed before
// it is fetched, and no podcast is left behind.
func TestAddPrivateFailsClosed(t *testing.T) {
	t.Parallel()

	tests := map[string]func(lib *Library){
		"no store": func(*Library) {},
		"store does not open": func(lib *Library) {
			lib.UseSecrets(func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable })
		},
		"store down": func(lib *Library) { useMemory(lib).SetDown(true) },
	}

	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db, host := newStore(t), newPrivateHost(t)
			lib := NewLibrary(db, httpx.NewClient())
			setup(lib)

			_, err := lib.Add(t.Context(), host.QueryURL())
			require.ErrorIs(t, err, private.ErrNoSecrets)

			_, err = lib.AddPrivate(t.Context(), host.PathURL())
			require.ErrorIs(t, err, private.ErrNoSecrets)

			assert.Zero(t, host.Requests(), "nothing is fetched")

			all, err := List(t.Context(), db)
			require.NoError(t, err)
			assert.Empty(t, all)
		})
	}
}

// TestAddPrivateStoreFails covers a secrets store that cannot keep the address. The podcast's row
// is taken out again, also when the add is canceled while the store keeps it. An address too long
// for the store is refused before anything is fetched.
func TestAddPrivateStoreFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// set is the store's Set. The test builds it from the cancel function of the context the
		// add runs under.
		set func(cancel context.CancelFunc) func(ctx context.Context, items map[string]secrets.Secret) error
		// want is the failure the add returns.
		want error
	}{
		{
			name: "store broken",
			set: func(context.CancelFunc) func(context.Context, map[string]secrets.Secret) error {
				return func(context.Context, map[string]secrets.Secret) error { return errStoreBroken }
			},
			want: errStoreBroken,
		},
		{
			name: "canceled",
			set: func(cancel context.CancelFunc) func(context.Context, map[string]secrets.Secret) error {
				return func(ctx context.Context, _ map[string]secrets.Secret) error {
					cancel()

					return ctx.Err()
				}
			},
			want: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			db, host := newStore(t), newPrivateHost(t)
			creds := secretsmocks.NewMockStore(t)
			creds.EXPECT().Set(mock.Anything, mock.Anything).RunAndReturn(tt.set(cancel)).Once()

			lib := NewLibrary(db, httpx.NewClient())
			lib.UseSecrets(func(context.Context) (secrets.Store, error) { return creds, nil })

			_, err := lib.Add(ctx, host.QueryURL())
			require.ErrorIs(t, err, tt.want)

			all, err := List(t.Context(), db)
			require.NoError(t, err)
			assert.Empty(t, all, "no row is left without its address")
		})
	}

	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	lib.UseSecrets(func(context.Context) (secrets.Store, error) { return secretsmocks.NewMockStore(t), nil })

	_, err := lib.Add(t.Context(), host.QueryURL()+strings.Repeat("x", secretsLimit))
	require.ErrorIs(t, err, private.ErrTooLong)
	assert.Zero(t, host.Requests())
}

// TestAddPrivateFreesTheWriter covers keeping a private feed's address outside the database
// writer's transaction. Another write made while the secrets store keeps the address goes
// through. It does not wait for a keyring call that may wait on the user.
func TestAddPrivateFreesTheWriter(t *testing.T) {
	t.Parallel()

	db, host := newStore(t), newPrivateHost(t)
	creds := &writingStore{Memory: secretstest.NewMemory(), db: db}

	lib := NewLibrary(db, httpx.NewClient())
	lib.UseSecrets(func(context.Context) (secrets.Store, error) { return creds, nil })

	podcast, err := lib.AddPrivate(t.Context(), host.PathURL())
	require.NoError(t, err)
	assert.Equal(t, map[string]secrets.Secret{private.FeedItem(podcast.ID): secrets.New(host.PathURL())}, creds.Items())
}

// Set writes to the database, giving up after 2 seconds, and then keeps the items.
//
// Parameters:
//   - ctx: bounds the write and the call.
//   - items: the secrets by item name.
//
// Returns:
//   - error: the write failure, such as the writer held past the 2 seconds.
func (s *writingStore) Set(ctx context.Context, items map[string]secrets.Secret) error {
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	err := s.db.Write(writeCtx, func(*sql.Tx) error { return nil })
	if err != nil {
		return fmt.Errorf("write while keeping the items: %w", err)
	}

	return s.Memory.Set(ctx, items)
}

// TestCountPrivate covers counting the private podcasts, which are those whose address is in the
// secrets store and those whose row still has its credentials.
func TestCountPrivate(t *testing.T) {
	t.Parallel()

	db, host := newStore(t), newPrivateHost(t)
	lib, _ := addFeed(t, db, newFeedServer(t, rssWith("Public", "A=a")))
	useMemory(lib)

	_, err := lib.Add(t.Context(), host.QueryURL())
	require.NoError(t, err)

	insertLegacy(t, db, "https://feeds.example/show?auth="+testToken, "https://cdn.example/1.mp3?sig="+testToken)

	count, err := countPrivate(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

// TestRefreshPrivate covers refreshing a private feed:
//   - the library fetches it at its full address from the secrets store.
//   - a new episode is added without its audio address. The library keeps that in memory, so
//     playing the episode fetches nothing more.
//   - a library without the store cannot refresh it.
func TestRefreshPrivate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	useMemory(lib)

	podcast, err := lib.AddPrivate(ctx, host.PathURL())
	require.NoError(t, err)

	host.set(strings.Replace(privateFeed, "<item>", `<item><title>Bonus Three</title><guid>mo-3</guid>
		<pubDate>Sat, 10 Oct 2026 07:00:00 GMT</pubDate><enclosure url="%[1]s/audio/3.mp3?sig=%[2]s"
		type="audio/mpeg"/></item><item>`, 1))

	results, err := lib.Refresh(ctx, "")
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.Equal(t, 1, results[0].New)

	newest, err := pickEpisode(ctx, db, &podcast, "1")
	require.NoError(t, err)
	assert.Equal(t, "Bonus Three", newest.Title)
	assert.Empty(t, newest.EnclosureURL)
	assert.False(t, rowsHold(t, db, testToken))

	address, err := lib.Enclosure(ctx, &newest)
	require.NoError(t, err)
	assert.Equal(t, host.server.URL+"/audio/3.mp3?sig="+testToken, address)
	assert.Equal(t, 2, host.Requests(), "the refresh's fetch gave the address")

	results, err = NewLibrary(db, httpx.NewClient()).Refresh(ctx, "")
	require.NoError(t, err)
	require.ErrorIs(t, results[0].Err, private.ErrNoSecrets)
}

// TestRemovePrivate covers unsubscribing from a private podcast, whose address leaves the secrets
// store with its row, unless the store is down, which keeps both.
func TestRemovePrivate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	creds := useMemory(lib)

	_, err := lib.Add(ctx, host.QueryURL())
	require.NoError(t, err)

	down := NewLibrary(db, httpx.NewClient())
	useMemory(down).SetDown(true)

	_, err = down.Remove(ctx, "Members Only")
	require.ErrorIs(t, err, private.ErrNoSecrets)

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "the podcast stays while its address cannot leave the store")

	removed, err := lib.Remove(ctx, "Members Only")
	require.NoError(t, err)
	assert.Equal(t, "Members Only", removed.Title)
	assert.Empty(t, creds.Items())

	all, err = List(ctx, db)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestFindPrivate covers naming a private podcast by its full address, which finds it. The name
// [private.SafeName] sends to the running gofi in its place finds it too. An address with
// credentials that matches no podcast is refused, and the refusal leaves the credentials out.
func TestFindPrivate(t *testing.T) {
	t.Parallel()

	db, host := newStore(t), newPrivateHost(t)
	lib := NewLibrary(db, httpx.NewClient())
	useMemory(lib)

	added, err := lib.Add(t.Context(), host.QueryURL())
	require.NoError(t, err)

	found, err := Find(t.Context(), db, host.QueryURL())
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)

	found, err = Find(t.Context(), db, private.SafeName(host.QueryURL()))
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID, "the name sent to the running gofi")

	_, err = Find(t.Context(), db, host.server.URL+"/other.xml?token="+testToken)
	require.ErrorIs(t, err, ErrNoPodcast)
	assert.NotContains(t, err.Error(), testToken)
}

// TestPrivateLeaks covers the failures around private feeds, whose token is in the query string,
// the user info, or the path:
//   - a refused refresh and the refresher's log of it.
//   - a host that is gone, for a refresh, a play, and an add.
//   - a name that matches nothing.
//
// The token is absent from each error, each log line, and each row.
func TestPrivateLeaks(t *testing.T) {
	t.Parallel()

	for name, address := range map[string]func(host *privateHost) string{
		"query": (*privateHost).QueryURL, "user info": (*privateHost).AuthURL, "path": (*privateHost).PathURL,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			db, host := newStore(t), newPrivateHost(t)
			lib := NewLibrary(db, httpx.NewClient())
			useMemory(lib)

			var logged bytes.Buffer

			log := zerolog.New(&logged)

			_, err := lib.AddPrivate(ctx, address(host))
			require.NoError(t, err)

			failures := make([]error, 0, 4)

			host.fail(http.StatusInternalServerError)
			(&refresher{lib: lib, tried: map[int64]time.Time{}}).round(ctx, 0, &log)

			host.server.Close()

			results, err := lib.Refresh(ctx, "")
			require.NoError(t, err)
			failures = append(failures, results[0].Err)

			fresh := NewLibrary(db, httpx.NewClient())
			useMemory(fresh)

			episodes, err := Episodes(ctx, db, results[0].Podcast.ID, 0)
			require.NoError(t, err)

			_, err = fresh.Enclosure(ctx, &episodes[0])
			failures = append(failures, err)

			_, err = lib.AddPrivate(ctx, strings.Replace(address(host), "feed", "other", 1))
			failures = append(failures, err)

			_, err = Find(ctx, db, address(host)+"&more")
			failures = append(failures, err)

			assert.Contains(t, logged.String(), "could not refresh a podcast")
			assert.NotContains(t, logged.String(), testToken)

			for i, failure := range failures {
				require.Error(t, failure, "%+v", i)
				assert.NotContains(t, failure.Error(), testToken, "%+v", i)
			}

			assert.False(t, rowsHold(t, db, testToken))
		})
	}
}

// insertLegacy inserts a podcast whose row holds its full feed address.
//
// A private feed's row is kept that way until [Library.Seal] moves its address. The podcast has
// cover art and episodes whose addresses hold the token. The rows are written and then rewritten,
// so the free space of their pages holds copies of the old values.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - rawURL: the feed's full address.
//   - enclosures: each episode's audio address, with its GUID.
//
// Returns:
//   - int64: the podcast's ID.
func insertLegacy(t *testing.T, db *store.Store, rawURL string, enclosures ...string) int64 {
	t.Helper()

	var id int64

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		err := tx.QueryRowContext(t.Context(), `INSERT INTO podcasts (feed_url, title, image_url, added)
			VALUES (?, '', 'https://cdn.example/cover.jpg?sig=`+testToken+`', 1) RETURNING id`, rawURL).Scan(&id)
		if err != nil {
			return err
		}

		for i, enclosure := range enclosures {
			_, err = tx.ExecContext(t.Context(), `INSERT INTO episodes (podcast_id, guid, title, enclosure_url,
				position_ms) VALUES (?, ?, ?, ?, 5000)`, id, enclosure, fmt.Sprintf("Old %d", i+1), enclosure)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `UPDATE podcasts SET title = 'Legacy', author = 'Someone Who Talks'
			WHERE id = ?`, id)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(t.Context(), `UPDATE episodes SET description = 'A description long enough to
			move the row to other bytes of its page.' WHERE podcast_id = ?`, id)

		return err
	}))

	return id
}

// TestStart covers readying the podcasts at startup:
//   - a private feed's address that is still in a row moves to the secrets store startup opened.
//   - the log counts it without the address.
//   - without private podcasts, Start returns without opening a store.
//   - a store that cannot be opened turns the private podcasts off with a warning.
//   - a start that is canceled does not say that it moved anything.
func TestStart(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := "tok-55c0e1d7a2"

	db := storetest.Open(t)

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	opts := &StartOptions{
		Creds: nil,
		OpenNow: func(context.Context) (secrets.Store, error) {
			require.Fail(t, "no private podcast, so no store is opened")

			return nil, errLockedStore
		},
		OpenLater: func(context.Context) (secrets.Store, error) { return nil, errLockedStore },
		HTTP:      httpx.NewClient(),
	}

	pods, creds := Start(ctx, db, opts, &log)
	assert.NotNil(t, pods)
	assert.Nil(t, creds)
	assert.Empty(t, logged.String())

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO podcasts (feed_url, title, added) VALUES (?, 'Legacy', 1)`,
			"https://feeds.example/show?auth="+token)

		return execErr
	}))

	memory := secretstest.NewMemory()
	opts.Creds = memory

	_, creds = Start(ctx, db, opts, &log)
	assert.Equal(t, memory, creds)
	assert.Len(t, memory.Items(), 1)
	assert.Contains(t, logged.String(), "moved the private podcast feeds to the secrets store")
	assert.NotContains(t, logged.String(), token)

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.True(t, all[0].Private)

	opts.Creds = nil
	opts.OpenNow = func(context.Context) (secrets.Store, error) { return nil, errLockedStore }

	_, creds = Start(ctx, db, opts, &log)
	assert.Nil(t, creds)
	assert.Contains(t, logged.String(), "private podcasts are off")

	logged.Reset()

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	_, creds = Start(canceled, db, opts, &log)
	assert.Nil(t, creds)
	assert.Contains(t, logged.String(), "could not check for private podcast feeds in the database")
	assert.NotContains(t, logged.String(), "moved the private podcast feeds")
}
