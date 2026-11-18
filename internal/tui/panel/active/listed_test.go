// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active_test

import (
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/podcasttest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
)

// localName is what the local files are called.
const localName = "Local"

// TestMenuEntries covers the entries listing every source in display order, with its status, its
// count once known, and a server's host.
func TestMenuEntries(t *testing.T) {
	t.Parallel()

	list := active.MockSources(t, 3)
	list[1].Status = source.StatusOffline
	list[2].Host = "music.home.lan"

	set := sourcelist.NewFollower(list)
	set.Tallied("s0", sourcelist.CountAlbums, 1046)
	set.Tallied("s2", sourcelist.CountAlbums, 0)

	assert.Equal(t, []sourcelist.Choice{
		{Key: "s0", Name: "source 0", Host: "", Count: 1046, Status: source.StatusUnchecked, Counted: true},
		{Key: "s1", Name: "source 1", Host: "", Count: 0, Status: source.StatusOffline, Counted: false},
		{Key: "s2", Name: "source 2", Host: "music.home.lan", Count: 0, Status: source.StatusUnchecked, Counted: true},
	}, set.SidebarChoices(sourcelist.CountAlbums))

	assert.Empty(t, sourcelist.NewFollower(nil).SidebarChoices(sourcelist.CountAlbums))
}

// TestClock covers clock formatting hours and clamping negative durations to zero.
func TestClock(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1:02:03", format.Clock(time.Hour+2*time.Minute+3*time.Second))
	assert.Equal(t, "0:00", format.Clock(-time.Second))
}

// TestUnlistedStatus covers internet radio showing as connected, and any other source the
// sidebar does not list as not checked yet.
func TestUnlistedStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, source.StatusConnected, sourcelist.UnlistedStatus(source.RadioKey))
	assert.Equal(t, source.StatusUnchecked, sourcelist.UnlistedStatus(source.LocalKey))
	assert.Equal(t, source.StatusUnchecked, sourcelist.UnlistedStatus("subsonic:9"))
}

// TestSidebarName covers a source named as the sidebar lists it, and one the sidebar does not list,
// such as Podcast, by its kind.
//
// The Favorites detail of the Playlists view names the source of each favorite that can still
// play. A server's track can play while its account is kept, and a podcast episode while gofi
// keeps it. The sign-in fake declares the label of each kind.
func TestSidebarName(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db := openStore(t)
		home := addAccount(t, db, accounts.KindSubsonic)
		cloud := addAccount(t, db, accounts.KindSoundCloud)
		episode := keepEpisode(t, db)

		liked := favorites.NewLibrary(db)
		for _, item := range []queue.Item{
			{Source: home.Key(), Ref: "t1", Title: "Angel"},
			{Source: cloud.Key(), Ref: "t2", Title: "Teardrop"},
			episode,
		} {
			fav, err := favorites.FromItem(&item, favorites.KindTrack)
			require.NoError(t, err)

			_, err = liked.Add(t.Context(), &fav)
			require.NoError(t, err)
		}

		srcs := rig.Over(rig.ListingBrowser(source.LocalKey, 0, 0), rig.ListingBrowser(home.Key(), 0, 0))
		srcs[1].Key, srcs[1].Name, srcs[1].Kind = home.Key(), "Home server", accounts.KindSubsonic

		r := rig.New(t, &rig.Config{Settings: nil, Sources: srcs, Options: func(opts *tui.Options) {
			opts.Playlists, opts.Favorites, opts.History = playlists.NewLibrary(db), liked, history.NewLog(db)
			opts.SignIn = accountstest.NewAccounts(t)
		}})
		r.Start()
		r.Size(120, 36)
		r.Press("4", "enter")

		assert.Contains(t, frameRow(t, r, "Angel"), "Home server")
		assert.Contains(t, frameRow(t, r, episode.Title), "Podcast")
		assert.Contains(t, frameRow(t, r, "Teardrop"), "SoundCloud", "an unlisted source shows its kind's label")
	})
}

// openStore opens a database of its own in the test's temporary directory, which the test closes.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// addAccount records a source of a kind in db, named for its kind and with no credentials, as an
// add records it once the source signed in.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - kind: the source's kind, such as subsonic.
//
// Returns:
//   - accounts.Account: the source as recorded.
func addAccount(t *testing.T, db *store.Store, kind string) accounts.Account {
	t.Helper()

	acct, err := accounts.Add(t.Context(), db, nil, &accounts.Account{
		Added: time.Time{}, Kind: kind, Name: kind, URL: "https://music.example.com", User: "", Server: "",
		Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, err)

	return acct
}

// keepEpisode subscribes db to the podcast of a fake podcast host and returns the queue item of
// its newest episode, which gofi then keeps.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - queue.Item: the episode's item.
func keepEpisode(t *testing.T, db *store.Store) queue.Item {
	t.Helper()

	host := podcasttest.New()
	defer host.Close()

	podcast, err := podcasts.NewLibrary(db, httpx.NewClient()).Add(t.Context(), host.URL())
	require.NoError(t, err)

	episodes, err := podcasts.Episodes(t.Context(), db, podcast.ID, 1)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	return podcasts.Item(&podcast, &episodes[0])
}
