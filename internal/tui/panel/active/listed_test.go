// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active_test

import (
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/podcasttest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	recorded "github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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
// The Favorites detail of the Playlists view shows the source's name for each favorite that can
// still play. A server's track can play while its account is kept, and a podcast episode while
// gofi keeps it. The sign-in fake declares the label of each kind.
func TestSidebarName(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db := openStore(t)
		home := addAccount(t, db, accounts.KindSubsonic)
		cloud := addAccount(t, db, accounts.KindSoundCloud)
		episode := keepEpisode(t, db)

		liked := favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat))
		for _, item := range []queue.Item{
			{Source: home.Key(), Ref: "t1", Title: "Angel"},
			{Source: cloud.Key(), Ref: "t2", Title: "Teardrop"},
			episode,
		} {
			fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
			require.NoError(t, err)

			_, err = liked.Toggle(t.Context(), []favorites.Favorite{fav})
			require.NoError(t, err)
		}

		srcs := rig.Over(rig.ListingBrowser(source.LocalKey, 0, 0), rig.ListingBrowser(home.Key(), 0, 0))
		srcs[1].Key, srcs[1].Name, srcs[1].Kind = home.Key(), "Home server", accounts.KindSubsonic

		r := rig.New(t, &rig.Config{Settings: nil, Sources: srcs, Options: func(opts *assembly.Options) {
			opts.Playlists, opts.Favorites, opts.History = playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat)), liked, history.NewLog(db)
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

// TestListedKey covers the source the sidebar marks: the Playlists view's source while that view
// is open, and the active source in any other view.
func TestListedKey(t *testing.T) {
	t.Parallel()

	sources := active.NewSources(t.Context(), sourcelist.NewFollower(active.MockSources(t, 3)))
	require.True(t, sources.Activate("s1"))

	lists := mocks.NewMockListsView(t)
	lists.EXPECT().SourceKey().Return("s2")

	open := panelview.TabPlaylists
	listed := active.NewListed(sources, lists, nil, func() panelview.TabNumber { return open }, nil)

	assert.Equal(t, "s2", listed.ListedKey())

	open = panelview.TabAlbums
	assert.Equal(t, "s1", listed.ListedKey())

	open = panelview.TabSources
	assert.Equal(t, "s1", listed.ListedKey())
}

// TestListSources covers the list taking every source with its count of what the open view counts.
//
// The list marks the source the open view lists, or none for gofi's own playlists, and hands out a
// copy.
func TestListSources(t *testing.T) {
	t.Parallel()

	list := active.MockSources(t, 3)
	list[1].Status = source.StatusOffline

	follower := sourcelist.NewFollower(list)
	follower.Tallied("s0", sourcelist.CountArtists, 12)

	sources := active.NewSources(t.Context(), follower)
	require.True(t, sources.Activate("s1"))

	lists := mocks.NewMockListsView(t)
	lists.EXPECT().SourceKey().Return("")

	open, count := panelview.TabArtists, sourcelist.CountArtists
	listed := active.NewListed(sources, lists, nil,
		func() panelview.TabNumber { return open }, func() sourcelist.CountKind { return count })
	assert.Empty(t, listed.Choices(), "nothing is listed before the first listing")

	listed.ListSources()
	assert.Equal(t, follower.SidebarChoices(sourcelist.CountArtists), listed.Choices())
	assert.Equal(t, 12, listed.Choices()[0].Count, "the count is what the open view counts")
	assert.Equal(t, 1, listed.Marked(), "the active source is marked")

	open, count = panelview.TabPlaylists, sourcelist.CountPlaylists
	listed.ListSources()
	assert.False(t, listed.Choices()[0].Counted, "the Playlists view counts playlists")
	assert.Equal(t, -1, listed.Marked(), "gofi's own playlists are not listed")

	choices := listed.Choices()
	choices[0].Name = "changed"
	assert.Equal(t, "source 0", listed.Choices()[0].Name, "the list hands out a copy")
}

// TestListedNames covers a source named as the sidebar lists it, with a server's host in its title.
//
// The test also covers its status. A source the sidebar does not list is named by its kind and
// shows connected for internet radio and unchecked for any other.
func TestListedNames(t *testing.T) {
	t.Parallel()

	list := active.MockSources(t, 2)
	list[1].Host, list[1].Status = "music.home.lan", source.StatusOffline

	listed := active.NewListed(
		active.NewSources(t.Context(), sourcelist.NewFollower(list)), mocks.NewMockListsView(t), nil,
		func() panelview.TabNumber { return panelview.TabAlbums },
		func() sourcelist.CountKind { return sourcelist.CountAlbums },
	)
	listed.ListSources()

	assert.Equal(t, format.Join("source 1", "music.home.lan"), listed.SourceTitle("s1"))
	assert.Equal(t, "source 0", listed.SourceTitle("s0"), "a source without a host shows its name")
	assert.Equal(t, "source 1", listed.SourceName("s1"))
	assert.Equal(t, source.StatusOffline, listed.Status("s1"))

	assert.Equal(t, source.RadioLabel, listed.SourceTitle(source.RadioKey))
	assert.Equal(t, source.RadioLabel, listed.SourceName(source.RadioKey))
	assert.Equal(t, source.StatusConnected, listed.Status(source.RadioKey))
	assert.Equal(t, source.StatusUnchecked, listed.Status("subsonic:9"))
}

// TestSignInWarnsOnce covers a source that needs signing in as the TUI is built warning once, as
// the TUI starts.
//
// A message warns of no source that needed signing in already. The TUI lists its sources as it is
// built. The first message then finds the source among those already listed.
func TestSignInWarnsOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srcs := rig.Over(rig.ListingBrowser(source.LocalKey, 0, 0), rig.ListingBrowser("server:1", 0, 0))
		srcs[1].Kind, srcs[1].Status = accounts.KindSubsonic, source.StatusSignIn

		title := toast.SignInTitle(srcs[1].Name)
		r := rig.New(t, &rig.Config{Sources: srcs, HoldTimers: true})

		r.Size(120, 36)
		assert.NotContains(t, r.Frame(), title, "the first message finds the source listed already")

		r.Start()
		assert.Contains(t, r.Frame(), title, "the start warns of the source")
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

	acct := recorded.Add(t, db, nil, &accounts.Account{
		Added: time.Time{}, Kind: kind, Name: kind, URL: "https://music.example.com", User: "", Server: "",
		Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)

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

	return ipctest.Played(t, db, podcast.Title, "1")
}
