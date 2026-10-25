// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
)

// favoritesChangedMsg reports that the favorites changed, such as through gofi favorite add over
// the socket, so the views mark their rows again and an open Favorites detail lists them again.
type favoritesChangedMsg struct{}

// favoriteToggledMsg reports how a press of the favorite key went.
type favoriteToggledMsg struct {
	// err is why the favorites did not change, or nil.
	err error
	// stream is the address of the queued radio stream the press marked as its station, or "",
	// whose mark follows at once.
	stream string
	// fav is the favorite the press marked or unmarked.
	fav favorites.Favorite
	// added reports whether the press marked it, rather than unmarked it.
	added bool
}

// Keys and copy of the favorites, from the keymap board and the favorites toasts legend.
const (
	// toastFavoredTitle reports a favorite marked.
	toastFavoredTitle = "Added to favorites"
	// toastUnfavoredTitle reports a favorite unmarked.
	toastUnfavoredTitle = "Removed from favorites"
	// toastFavoriteFailedTitle reports a favorite that could not change. No board shows it.
	toastFavoriteFailedTitle = "Could not change favorites"
)

// errNoStations is the failure of a station favorite in a TUI that keeps no stations.
var errNoStations = errors.New("gofi keeps no stations here")

// toggleFavorite marks the row under the cursor as a favorite, or unmarks it when it is one: a
// track, an album, an artist or a station, a row of Favorites or Recently played, a queue entry,
// or what plays while the Now playing view shows. The favorites say what the row is now, so the press never
// acts on a mark that is out of date.
//
// Returns:
//   - tea.Cmd: the change, which delivers a favoriteToggledMsg, or nil while gofi keeps no
//     favorites or the cursor is on no such row.
func (m *Model) toggleFavorite() tea.Cmd {
	lib := m.opts.Favorites

	row, ok := m.actionRow()
	if lib == nil || !ok {
		return nil
	}

	kept, stream := m.opts.Radio.Stations, ""
	if row.item != nil && row.item.Source == sources.RadioKey {
		stream = row.item.Ref
	}

	return m.run(func(ctx context.Context) tea.Msg {
		fav, err := favoriteOf(ctx, lib, kept, &row)
		if err != nil {
			return favoriteToggledMsg{err: err, fav: fav, stream: stream, added: false}
		}

		msg := toggled(ctx, lib, &fav)

		msg.stream = stream

		return msg
	})
}

// toggled marks a favorite, or unmarks it when it is one, as the favorites say it is now.
//
// Parameters:
//   - ctx: bounds the queries.
//   - lib: the favorites.
//   - fav: the favorite.
//
// Returns:
//   - favoriteToggledMsg: how the change went.
func toggled(ctx context.Context, lib *favorites.Library, fav *favorites.Favorite) favoriteToggledMsg {
	added, err := lib.Toggle(ctx, fav)

	return favoriteToggledMsg{err: err, fav: *fav, stream: "", added: added}
}

// landFavorite takes in a press of the favorite key: the row's mark follows at once, the views
// that list the favorites list them again, and a toast names what changed, or says it could not.
//
// Parameters:
//   - msg: how the press went.
//
// Returns:
//   - tea.Cmd: the toast's timer and the commands that list the favorites again.
func (m *Model) landFavorite(msg *favoriteToggledMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not change favorites")

		return m.view.toasts.Push(toast.Error, toastFavoriteFailedTitle, toast.LogBody)
	}

	m.view.marks.Set(msg.fav.Key(), msg.added)

	if msg.stream != "" {
		m.view.marks.Set(marks.Stream(msg.stream), msg.added)
	}

	title := toastUnfavoredTitle
	if msg.added {
		title = toastFavoredTitle
	}

	return tea.Batch(m.view.toasts.Push(toast.Info, title, format.Join(msg.fav.Title, msg.fav.Artist)),
		m.favoritesChanged())
}

// favoritesChanged follows a change to the favorites: the views mark their rows again, the Radio
// view lists its stations again, favorites first, and the Playlists view, while it lists gofi's
// own lists, lists them again, with an open Favorites detail.
//
// Returns:
//   - tea.Cmd: the commands that list them again.
func (m *Model) favoritesChanged() tea.Cmd {
	m.view.marks.Changed()

	return tea.Batch(m.view.radio.Reload(), m.playlistsChanged())
}

// favoriteOf returns the favorite a row is, or would be once marked.
//
// Parameters:
//   - ctx: bounds the lookups a station or the current item needs.
//   - lib: the favorites.
//   - kept: the stations the user keeps, which find a played station by its ID, or nil.
//   - row: the row.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: why the row is no favorite gofi keeps.
func favoriteOf(
	ctx context.Context, lib *favorites.Library, kept StationEditor, row *actionRow,
) (favorites.Favorite, error) {
	switch {
	case row.favorite != nil:
		return *row.favorite, nil
	case row.item != nil:
		fav, err := lib.Current(ctx, row.item, favorites.KindTrack)
		if err != nil {
			return favorites.Favorite{}, fmt.Errorf("find favorite: %w", err)
		}

		return fav, nil
	case row.play != nil && row.kind == favorites.KindStation:
		if kept == nil {
			return favorites.Favorite{}, errNoStations
		}

		station, err := kept.Find(ctx, row.play.Ref)
		if err != nil {
			return favorites.Favorite{}, fmt.Errorf("find station: %w", err)
		}

		return favorites.FromStation(&station), nil
	case row.play != nil:
		item := gofi.PlayItem(row.play)

		return favorites.FromItem(&item, favorites.KindTrack) //nolint:wrapcheck // The kinds' errors say what failed.
	default:
		return listedFavorite(row)
	}
}

// listedFavorite returns the favorite of a row a listing shows: a track, an album, an artist or
// a station of the Radio view.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: why the row is no favorite gofi keeps.
func listedFavorite(row *actionRow) (favorites.Favorite, error) {
	switch row.kind {
	case favorites.KindAlbum:
		return favorites.FromAlbum(&row.album), nil
	case favorites.KindArtist:
		return favorites.FromArtist(&row.artist), nil
	case favorites.KindStation:
		station := stations.Station{
			Added: row.station.Added, Name: row.station.Name, URL: row.station.URL, Genre: row.station.Genre,
			Codec: row.station.Codec, Country: row.station.Country, Description: "", Homepage: "", UUID: "",
			ID: row.station.ID, Kbps: row.station.Kbps, Variable: row.station.Variable,
		}

		return favorites.FromStation(&station), nil
	case favorites.KindTrack, favorites.AnyKind:
		item := playback.ItemOf(row.track)

		return favorites.FromItem(&item, favorites.KindTrack) //nolint:wrapcheck // The kinds' errors say what failed.
	default:
		return favorites.Favorite{}, favorites.ErrBadKind
	}
}

// favoritesAsk handles what the rows of Favorites and Recently played ask for: a favorite
// unmarked, a station played, and an album or an artist opened on its source.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the ask starts, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) favoritesAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case playlistsview.UnfavorAskMsg:
		return m.removeFavorite(msg.Favorite), true
	case playlistsview.StationAskMsg:
		return m.playStation(msg.Ref), true
	case playlistsview.AlbumAskMsg:
		return m.openFavoriteAlbum(&msg.Favorite), true
	case playlistsview.ArtistAskMsg:
		return m.openArtist(&msg.Artist), true
	default:
		return nil, false
	}
}

// removeFavorite unmarks a favorite of Favorites, as the favorite key does on a favorite.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - tea.Cmd: the change, which delivers a favoriteToggledMsg, or nil while gofi keeps no
//     favorites.
func (m *Model) removeFavorite(fav favorites.Favorite) tea.Cmd {
	lib := m.opts.Favorites
	if lib == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		_, err := lib.Remove(ctx, fav.Key())
		if err != nil {
			err = fmt.Errorf("remove favorite: %w", err)
		}

		return favoriteToggledMsg{err: err, fav: fav, stream: "", added: false}
	})
}

// playStation plays the station a row of Favorites or Recently played names, found by its ID
// among the stations the user added.
//
// Parameters:
//   - ref: the station's ID.
//
// Returns:
//   - tea.Cmd: the play, which delivers an errMsg when it fails.
func (m *Model) playStation(ref string) tea.Cmd {
	kept, player := m.opts.Radio.Stations, m.ctrl
	if kept == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		station, err := kept.Find(ctx, ref)
		if err != nil {
			return errMsg{err: err}
		}

		item := stations.Item(station.Name, station.URL, station.Codec, station.Kbps)

		err = player.Play(ctx, []playback.Item{item}, 0)
		if err != nil {
			return errMsg{err: fmt.Errorf("play station: %w", err)}
		}

		return nil
	})
}

// openFavoriteAlbum opens the album detail of a favorite album on its source, which becomes the
// active one, and asks the source for its tracks. The Albums tab lists the source from the top
// under it.
//
// Parameters:
//   - fav: the album's favorite.
//
// Returns:
//   - tea.Cmd: the commands that load the album's tracks and the source's first albums, or nil
//     when the TUI does not list its source.
func (m *Model) openFavoriteAlbum(fav *favorites.Favorite) tea.Cmd {
	if !m.lineup.activate(fav.Source) {
		return nil
	}

	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	m.view.tab = tabAlbums
	m.view.lists.Close()
	m.view.albums.Filter(albumsview.Artist{Ref: "", Name: ""})
	m.view.albums.Show()

	album := fav.AsAlbum()

	return tea.Batch(m.openAlbumDetail(&album, &src), m.view.albums.Load())
}
