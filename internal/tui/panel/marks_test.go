// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Copy of the favorites' toasts, as the favorites toasts legend words them.
const (
	// toastFavoredTitle reports a favorite marked.
	toastFavoredTitle = "Added to favorites"
	// toastUnfavoredTitle reports a favorite unmarked.
	toastUnfavoredTitle = "Removed from favorites"
	// toastFavoriteFailedTitle reports a favorite that could not change.
	toastFavoriteFailedTitle = "Could not change favorites"
)

// TestLoadMarks covers the marks following what the views show.
//
// Once the favorites answer, the Albums tab's favorite album is marked in the list. The current
// item is a favorite too, and is marked after the player's title. A change to the favorites made by
// a command marks them again.
func TestLoadMarks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		album := r.files.Listing[1]
		r.favor(t, favorites.FromAlbum(&album))

		angel := library.LocalTrack("Angel")
		item := queue.ItemOf(angel)
		fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
		require.NoError(t, err)
		r.favor(t, fav)

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		}))

		rows := r.Lines()
		assert.Contains(t, rows[fullTop+4], "* "+album.Title)
		assert.Contains(t, r.Frame(), "Angel *")

		_, err = r.favs.Remove(t.Context(), favorites.AlbumKey(&album))
		require.NoError(t, err)
		r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})

		assert.NotContains(t, r.Lines()[fullTop+4], "* "+album.Title, "a change by a command marks the rows again")
	})
}

// TestLoadMarksWithout covers a TUI whose gofi keeps no favorites, which asks nothing.
//
// It also covers a current item from a source the favorites keep nothing of. Such an item, like a
// stream of no station, is no favorite.
func TestLoadMarksWithout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		bare := noFavorites(t)
		assert.Nil(t, bare.Update(live.StateMsg(designtest.State())), "the TUI asks nothing")

		r := newListsRig(t)
		stream := stations.Item("Dead Air", "https://dead.example/air", "MP3", "", 128)
		playing := live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: stream, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		})

		r.Send(playing)
		require.Contains(t, r.Frame(), "Dead Air")
		assert.NotContains(t, r.Frame(), "Dead Air *", "the stream is no favorite")
		assert.Nil(t, r.Update(playing), "the item is asked about once")
	})
}

// TestWantedMarks covers the keys the views look up in the favorites, such as the Albums tab's
// albums and the album detail's album.
//
// A favorite marked while the detail shows marks the open album, and the Albums tab marks it again
// once the detail closes.
func TestWantedMarks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		album := r.files.Listing[0]

		r.Press(keymap.Enter)
		require.Contains(t, r.Lines()[0], "gofi › Albums › "+album.Title)

		r.favor(t, favorites.FromAlbum(&album))
		assert.Contains(t, r.Frame(), album.Title+" *", "the open album's own key")

		r.Press(keymap.Esc)
		assert.Contains(t, r.Lines()[fullTop+3], "* "+album.Title, "the Albums tab's albums")
	})
}

// TestPlaylistDetailMarkKeys covers the keys the marks look up for the Playlists view: the
// tracks of its detail while it shows, and none of its videos before it opens.
//
// A video favored after the Playlists view's listing was looked up shows its mark once the
// detail opens, which it would not had the listing looked it up first.
func TestPlaylistDetailMarkKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })

		favs := favorites.NewLibrary(db, queuetest.Empty, playliststest.FavoriteChecker{Gone: nil, Missing: nil})

		lister := &warmLister{
			AlbumsBrowser: rig.ListingBrowser(accountstest.YouTubeKey, 0, 0), gone: map[string]bool{},
			playlists: playliststest.YouTubePlaylistRows()[:3], videos: playliststest.LikedTracks()[:20],
			warmed: nil, mu: sync.Mutex{},
		}

		srcs := rig.Over(rig.ListingBrowser(source.LocalKey, 0, 0), lister)
		youtube := &srcs[1]
		youtube.Lists, youtube.Key, youtube.Name, youtube.Kind = lister, accountstest.YouTubeKey, "YouTube", accounts.KindYouTube
		youtube.Label, youtube.PlaylistsOnly = "YouTube", true

		r := rig.New(t, &rig.Config{
			Sources: srcs, HoldTimers: false, Settings: nil,
			Options: func(opts *assembly.Options) { opts.Favorites = favs },
		})
		r.Size(120, 36)
		r.Press(panelview.TabPlaylists.Key())
		require.Contains(t, r.Frame(), lister.playlists[0].Title, "the listing shows")

		video := queue.ItemOf(lister.videos[0])
		fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &video})
		require.NoError(t, err)

		_, err = favs.Toggle(t.Context(), []favorites.Favorite{fav})
		require.NoError(t, err)

		r.Press(keymap.Enter)
		require.Contains(t, r.Lines()[0], "gofi › Playlists › "+lister.playlists[0].Title, "the detail shows")
		assert.Contains(t, r.Frame(), "*  1  "+lister.videos[0].Title, "the detail's tracks are asked about")
	})
}

// TestToggleFavorite covers the favorite key on the row under the cursor, first on an album of the
// Albums tab and then on a track of its detail.
//
// A press marks the row and says so, and a second press unmarks it. Each press is followed at once
// by its mark.
func TestToggleFavorite(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.files.Tracks = library.DetailTracks()
		album := r.files.Listing[2]

		col, top := r.Cell("╭─ Albums")
		r.Click(col+3, top+3+2)

		r.Press("*")

		found, err := r.favs.Is(t.Context(), []favorites.Key{favorites.AlbumKey(&album)})
		require.NoError(t, err)
		assert.True(t, found[favorites.AlbumKey(&album)])
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: album.Title + " · " + album.Artist})
		assert.Contains(t, r.Lines()[fullTop+5], "* "+album.Title)

		r.Press(keymap.Enter)
		require.Contains(t, r.Lines()[0], "gofi › Albums › "+album.Title, "the detail shows")
		assert.Contains(t, r.Lines()[fullTop+2], album.Title+" *", "the detail marks a favorite album")

		r.Press("*")

		angel := r.files.Tracks[0]
		assert.Regexp(t, `\*  1  `+angel.Title+` `, r.Frame(), "the detail marks the track")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: "Angel · Massive Attack"})

		r.Press("*")

		assert.Regexp(t, `│   1  `+angel.Title+` `, r.Frame(), "the detail unmarks the track")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastUnfavoredTitle, Body: "Angel · Massive Attack"})

		page, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		assert.Len(t, page.Items, 1, "the album stays, the track goes")
	})
}

// TestPickedSharedKeys covers the shared keys on the tracks the user picked in the Tracks view: *
// marks them all with one toast that counts them, a second * unmarks them all, and P adds them to
// the playlist chosen in their order.
func TestPickedSharedKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })

		own := playlists.NewLibrary(db, queuetest.Empty, playliststest.RefChecker{})
		favs := favorites.NewLibrary(db, queuetest.Empty, playliststest.FavoriteChecker{Gone: nil, Missing: nil})
		_, err = own.Create(t.Context(), "Late Night")
		require.NoError(t, err)

		tracks := &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}
		r := rig.New(t, &rig.Config{Sources: rig.Over(tracks), HoldTimers: true, Options: func(opts *assembly.Options) {
			opts.Playlists, opts.Favorites = own, favs
		}})
		r.Size(120, 36)

		r.Press(panelview.TabTracks.Key(), keymap.Down, keymap.Select, keymap.SelectDown, keymap.SelectDown)

		picked := tracks.Listing[1:4]
		keys := make([]favorites.Key, 0, len(picked))

		for i := range picked {
			keys = append(keys, favorites.TrackKey(source.LocalKey, picked[i].Ref))
		}

		r.Press(keymap.Favorite)

		found, err := favs.Is(t.Context(), keys)
		require.NoError(t, err)
		assert.Len(t, found, 3, "every track picked is marked")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: "3 tracks"})

		r.Press(keymap.Favorite)

		found, err = favs.Is(t.Context(), keys)
		require.NoError(t, err)
		assert.Empty(t, found, "every track picked is unmarked")

		r.Press(keymap.AddTo, keymap.Enter)

		added, err := own.Find(t.Context(), "Late Night")
		require.NoError(t, err)
		assert.Equal(t, 3, added.Count)
	})
}

// TestDetailPicked covers picking tracks in the album detail through the whole TUI: ctrl and a
// click pick, the title counts them, esc drops them and leaves the detail open, and * marks them
// all.
func TestDetailPicked(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.files.Tracks = library.DetailTracks()

		col, top := r.Cell("╭─ Albums")
		r.Click(col+3, top+3+2)
		r.Press(keymap.Enter)
		require.Contains(t, r.Lines()[0], "gofi › Albums ›", "the detail shows")

		_, risingson := r.Cell("Risingson")
		_, teardrop := r.Cell("Teardrop")

		pick := func() {
			r.Send(tea.MouseClickMsg{X: col + 10, Y: risingson, Button: tea.MouseLeft, Mod: tea.ModCtrl})
			r.Send(tea.MouseClickMsg{X: col + 10, Y: teardrop, Button: tea.MouseLeft, Mod: tea.ModShift})
		}

		pick()
		assert.Contains(t, r.Lines()[top], "· 2 selected")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Lines()[top], "selected")
		assert.Contains(t, r.Lines()[0], "gofi › Albums ›", "the first esc drops the tracks picked")

		pick()
		r.Press(keymap.Favorite)
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: "2 tracks"})

		r.Press(keymap.Esc, keymap.Esc, keymap.Esc)
		assert.NotContains(t, r.Lines()[0], "gofi › Albums ›", "esc dismisses the toast, drops them, then goes back")
	})
}

// TestToggleFavoritePlaying covers the favorite key in the Now playing view, which marks what
// plays.
//
// The key marks a radio stream as its station. The test also covers the Radio view, whose favorite
// stations list first and show the favorite mark.
func TestToggleFavoritePlaying(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)

		_, err := stations.NewLibrary(r.db).AddStation(t.Context(), "dublab", "https://dublab.example/stream", stations.Details{})
		require.NoError(t, err)

		groove, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
		require.NoError(t, err)

		item := stations.Item(groove.Name, groove.URL, "MP3", "", 128)
		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		}))

		r.Press("o")
		require.Contains(t, r.Lines()[0], "gofi › Now playing")
		r.Press("*")

		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: "Groove Salad"})
		assert.Contains(t, r.Frame(), "Groove Salad *", "the player marks what plays")

		r.Press("o", panelview.TabRadio.Key())
		require.Contains(t, r.Frame(), "Radio 2 stations")

		col, _ := r.Cell("╭─ Radio")
		_, list := r.Cell("Station ")

		// marker reads the marker cell of a row of the Radio view, right of the view's left border.
		marker := func(row int) string { return ansi.Cut(r.Lines()[row], col+1, col+2) }

		rows := r.Lines()
		assert.Contains(t, rows[list+2], "Groove Salad", "a favorite station lists first")
		assert.Equal(t, style.GlyphPlaying, marker(list+2), "the playing marker shows over the favorite mark")
		assert.Contains(t, rows[list+3], "dublab")
		assert.Equal(t, " ", marker(list+3), "a station that is no favorite has no mark")

		r.Press(keymap.Down, "*")

		dublab := list + 2
		if !strings.Contains(r.Lines()[dublab], "dublab") {
			dublab = list + 3
		}

		assert.Equal(t, style.GlyphFavorite, marker(dublab), "the Radio view marks the station")

		r.Send(live.StateMsg(playback.State{Volume: 1}))

		assert.Equal(t, style.GlyphFavorite, marker(list+2), "with nothing playing, both stations show the mark")
		assert.Equal(t, style.GlyphFavorite, marker(list+3), "with nothing playing, both stations show the mark")

		page, err := r.favs.List(t.Context(), favorites.KindStation, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		assert.Len(t, page.Items, 2, "both stations are favorites")
		assert.Contains(t, r.CursorTexts("Radio"), "dublab", "the cursor keeps its station")
	})
}

// TestFavoritePlaying covers the player's favorite star and the favorite key of the mini player,
// which mark what plays.
//
// A click on the star marks the station that plays, says so and fills the star. A double-click
// unmarks it once. In the mini player, which shows no list, the favorite key marks it again.
func TestFavoritePlaying(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)

		groove, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
		require.NoError(t, err)

		item := stations.Item(groove.Name, groove.URL, "MP3", "", 128)
		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		}))

		// The star sits four cells after the repeat icon, past the sidebar's Favorites with its own ☆.
		col, row := r.Cell(style.GlyphRepeat)
		r.ClickAlone(col+4, row)

		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: "Groove Salad"})
		assert.Contains(t, r.Lines()[row], style.GlyphStar, "the star fills")
		assert.NotContains(t, r.Lines()[row], style.GlyphStarOutline)

		r.DoubleClick(col+4, row)
		assert.Contains(t, r.Lines()[row], style.GlyphStarOutline, "a double-click unmarks it once")

		// The mini player draws no toasts, which leaves its star to show what the key did. At 50
		// columns it has room for the star and the volume after it.
		r.Size(50, 8)
		r.Press(keymap.Favorite)

		assert.Contains(t, r.Frame(), style.GlyphStar, "the mini player's star fills")

		page, err := r.favs.List(t.Context(), favorites.KindStation, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		assert.Len(t, page.Items, 1, "the station is a favorite")
	})
}

// TestToggleFavoriteFails covers a favorite that cannot change and a TUI with no row under the
// cursor.
//
// The error toast reports the favorite that cannot change. The key does nothing in the TUI with no
// row.
func TestToggleFavoriteFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		require.NoError(t, r.db.Close())

		r.Press("*")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoriteFailedTitle, Body: ask.FailureBody(nil)})

		bare := noFavorites(t)
		bare.Send(live.StateMsg(designtest.State()))
		before := bare.Frame()

		bare.Press("*")
		assert.Equal(t, before, bare.Frame(), "gofi keeps no favorites")
		assert.Empty(t, bare.Toasts())
	})
}

// TestFavoritesDetailKeys covers enter on Favorites' rows.
//
// A station plays, and an album opens its detail on the Albums tab. An artist opens its albums
// there.
func TestFavoritesDetailKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, station := favoritesRig(t)
		text := r.Frame()
		assert.Contains(t, text, "1 track  ·  1 album  ·  1 artist  ·  1 station")
		assert.Contains(t, text, "x remove · esc back")

		r.Ctrl.EXPECT().Play(mock.Anything, []queue.Item{stations.Item(station.Name, station.URL, "", "", 0)}, 0).
			Return(nil).Once()

		r.Press(keymap.Down, keymap.Down, keymap.Enter)

		r.Press(keymap.Up, keymap.Enter)
		assert.Contains(t, r.Lines()[0], "gofi › Albums › "+r.files.Listing[1].Title, "the album's detail opens")

		r, _ = favoritesRig(t)
		r.Press(keymap.Enter)
		assert.Contains(t, r.Lines()[0], "gofi › Albums › Air", "the artist's albums open")
	})
}

// TestFavoritesRemove covers x on Favorites, which removes the favorite under the cursor at once
// and says so.
//
// Favorites then lists again with the cursor still in range. A TUI whose gofi keeps no favorites
// lists no Favorites, so x removes nothing.
func TestFavoritesRemove(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, station := favoritesRig(t)

		r.Press(keymap.Down, keymap.Down, keymap.Down, "x")

		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastUnfavoredTitle, Body: "Angel · Massive Attack"})
		require.Contains(t, r.Lines()[0], "gofi › Playlists › Favorites")
		assert.Contains(t, r.Frame(), "1–3 of 3")
		assert.Contains(t, r.CursorTexts("Favorites"), station.Name, "the cursor stays in range")

		bare := noFavorites(t)
		bare.Send(live.StateMsg(designtest.State()))
		bare.Size(120, 36)
		bare.Press(panelview.TabPlaylists.Key())
		require.NotContains(t, bare.Frame(), "Favorites")

		before := bare.Frame()

		bare.Press("x")
		assert.Equal(t, before, bare.Frame(), "gofi keeps no favorites")
	})
}

// TestRecentDetailKeys covers Recently played.
//
// Its plays list newest first, a station's by its name. enter on a station's play plays the station
// again.
func TestRecentDetailKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)

		station, err := stations.NewLibrary(r.db).AddStation(t.Context(), "NTS Radio 1", "https://nts.example/1", stations.Details{})
		require.NoError(t, err)

		r.played(t, new(queue.ItemOf(library.LocalTrack("Angel"))), time.Hour)
		r.played(t, new(stations.Item(station.Name, station.URL, "", "", 0)), time.Minute)

		r.openOwnLists(t)
		r.Press(keymap.Down, keymap.Enter)

		require.Contains(t, r.Lines()[0], "gofi › Playlists › Recently played")
		require.Contains(t, r.Frame(), "1–2 of 2")
		assert.Contains(t, r.Frame(), "2 plays")
		assert.Contains(t, r.Frame(), "Internet radio")

		r.Ctrl.EXPECT().Play(mock.Anything, []queue.Item{stations.Item(station.Name, station.URL, "", "", 0)}, 0).
			Return(nil).Once()
		r.Press(keymap.Enter)

		r.Send(ask.ChangedMsg{Kind: changes.KindHistory})
		assert.Contains(t, r.Frame(), "1–2 of 2", "a play that counted lists the plays again")
	})
}
