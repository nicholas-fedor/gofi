// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Browse handles the keys of the compact and full layouts:
//   - the view keys.
//   - the search and find keys.
//   - the keys that change the source.
//   - the favorite and add to playlist keys, which act on the row under the cursor.
//   - the key that shows what plays.
//   - the keys of the open view.
//
// Parameters:
//   - key: the key press.
//   - st: the playback state.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (p *Panel) Browse(key string, st *playback.State) tea.Cmd {
	if tab, ok := view.TabFor(key); ok {
		return p.tabs.Open(tab)
	}

	if key == keymap.Search {
		p.cover.OpenSearch()

		return nil
	}

	if key == keymap.Find && p.cover.OpenFind() {
		return nil
	}

	switch key {
	case keymap.Favorite:
		return p.toggleFavorite()
	case keymap.AddTo, keymap.AddToShift:
		return p.openAddTo()
	case keymap.ShowPlaying:
		return p.showPlaying(st)
	default:
		return nil
	}
}

// Crumbs returns the breadcrumb after the app name: the place of the view the main panel shows, as
// the view's [view.View.Crumbs] gives it, or the first run's while it shows.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func (p *Panel) Crumbs() []string {
	part := p.cover.ShownPart()
	if part == nil {
		return []string{caption.FirstRunLabel}
	}

	return part.Crumbs()
}

// Back goes back places in the view the main panel shows, as a click on a part of the breadcrumb
// does: it hands the view esc once for each place, and stops where the view does not take it. So
// the click goes no further than the view, and never closes what covers the tab as esc would.
//
// Parameters:
//   - places: how many places to go back.
//
// Returns:
//   - tea.Cmd: the commands the view starts, or nil.
func (p *Panel) Back(places int) tea.Cmd {
	part := p.cover.ShownPart()
	if part == nil {
		return nil
	}

	cmds := make([]tea.Cmd, 0, places)

	for range places {
		cmd, ok := part.Key(keymap.Esc, "")
		if !ok {
			break
		}

		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

// LandScan takes in a scan of the music folders: the first run's, the one gofi local scan asked
// for, or a rescan gofi started itself.
//
// A failed scan is logged. A scan that changed the index counts the local files again for the
// sidebar and their card. While they are the active source, it lists them again, with the cursor
// kept on its album where it can be.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the count and the commands for the local files' pages, or nil.
func (p *Panel) LandScan(msg *ask.ScannedMsg) tea.Cmd {
	if msg.Err != nil {
		p.log.Warn().Err(msg.Err).Msg("could not scan the music folders")

		return nil
	}

	if !msg.Changed {
		return nil
	}

	return tea.Batch(p.sources.CountLocal(p.run), p.RelistChanged(source.LocalKey))
}

// OpenAddMenu opens the add source menu over the Sources view, with the cursor on its first kind.
//
// The Sources view opens first when another view shows, as its key opens it. The compact and full
// layouts alone draw it.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the Sources view starts as it opens, or nil.
func (p *Panel) OpenAddMenu(width, height int) tea.Cmd {
	if !layout.Browses(layout.For(width, height)) {
		return nil
	}

	cmd := p.GoTo(view.TabSources)

	p.CloseMenus()

	p.sourcesView.OpenMenu()

	return cmd
}

// RefreshSource drops what the active source's browser keeps and lists the source again from its
// first album, with the artist filter kept.
//
// The Playlists view takes the key for its own source while it shows. The refresh starts a new
// generation, which cancels the requests made before it, so their pages never land. It is how a
// listing that failed to load is asked for again. An open album detail loads its tracks again too.
// The Artists or Tracks view, while it shows, lists the source again from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the album's tracks, or nil when there is no
//     source.
func (p *Panel) RefreshSource() tea.Cmd {
	p.sources.Refresh()

	return p.relist(view.Refreshed)
}

// RelistChanged lists a source again after its listings changed behind it: a scan changed the
// index of the local files, or gofi made a new copy of a music server's listings.
//
// Unlike a refresh, the cursor and the scroll position stay. The cursor goes back to its album once
// the album's row loads. An open album detail loads its tracks again. The Artists or Tracks view,
// while it shows, lists the source again from the top.
//
// Parameters:
//   - key: the key of the source whose listings changed.
//
// Returns:
//   - tea.Cmd: the commands for the pages around the cursor and the album's tracks, or nil
//     while another source is the active one.
func (p *Panel) RelistChanged(key string) tea.Cmd {
	src, ok := p.sources.Active()
	if !ok || src.Key != key {
		return nil
	}

	p.sources.Bump()

	return p.relist(view.Rescanned)
}

// OpenArtist shows an artist's albums.
//
// It makes the artist's source active and opens the Albums tab, whose view lists the artist's
// albums. The Now playing and Settings views close. The Search view closes without stopping, so
// esc can go back to its results.
//
// Parameters:
//   - artist: the artist, whose Source names the source to list and whose Ref filters it.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the artist's albums, or nil.
//   - bool: whether the albums open, which they do not for an artist with no Ref or from a source
//     the TUI does not list.
func (p *Panel) OpenArtist(artist *catalog.Artist) (tea.Cmd, bool) {
	if artist.Ref == "" || !p.sources.Activate(artist.Source) {
		return nil, false
	}

	p.cover.CloseCovers()
	p.cover.Search().Hide()

	p.tabs.Select(view.TabAlbums)

	return p.tabs.Msg(view.TabAlbums, view.OpenArtistMsg{Artist: *artist}), true
}

// OpenAlbum opens an album's detail on its source, which becomes the active one.
//
// The Albums tab opens under it and lists the source from the top. The Now playing and Settings
// views close. The tabs' details close, so the Playlists key goes back to its listing.
//
// Parameters:
//   - open: the album, whose Source names the source to list, and the track to put the cursor on.
//
// Returns:
//   - tea.Cmd: the commands that load the album's tracks and the source's first albums, or nil.
//   - bool: whether the detail opens, which it does not on a source the TUI does not list.
func (p *Panel) OpenAlbum(open *view.OpenAlbumMsg) (tea.Cmd, bool) {
	if !p.sources.Activate(open.Album.Source) {
		return nil, false
	}

	p.cover.CloseCovers()
	p.tabs.Select(view.TabAlbums)

	closed := p.tabs.PartsAll(view.TabKeyMsg{})

	return tea.Batch(closed, p.tabs.Msg(view.TabAlbums, *open)), true
}

// showPlaying opens the album of the track that plays with the cursor on the track. Where nothing
// plays, or the track has no album on a source the TUI lists, it opens the Queue view, whose
// cursor goes to the current entry.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - tea.Cmd: the commands the album or the Queue view starts as it opens, or nil.
func (p *Panel) showPlaying(st *playback.State) tea.Cmd {
	if item, ok := st.CurrentItem(); ok {
		row := view.ItemRow(&item)

		if open, ok := trackAlbum(&row); ok {
			if cmd, opened := p.OpenAlbum(&open); opened {
				return cmd
			}
		}
	}

	return p.GoTo(view.TabQueue)
}

// leaveArtist drops the artist filter and lists every album of the active source again, in a new
// generation.
//
// When the search the artist was opened from still holds its results, the Search view shows them
// again with the results in focus, over the albums that load under it.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the full list.
func (p *Panel) leaveArtist() tea.Cmd {
	p.sources.Bump()

	listed := p.tabs.PartsAll(view.ListingMsg{Why: view.Unfiltered})

	if p.cover.Search().Holds() {
		p.cover.Search().Resume()
	}

	return listed
}

// switchSource makes another source active and lists it from its first album.
//
// While the Artists or Tracks view shows, it also lists the source from its first artist or track.
// The switch starts a new generation, which cancels the requests made for the source before it.
// The views drop what only means something to the source before it, such as the artist filter and
// the album detail.
//
// Parameters:
//   - step: the move to the other source, such as the one to the source after the active one. It
//     reports whether the active source changed.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil when there is no other
//     source.
func (p *Panel) switchSource(step func() bool) tea.Cmd {
	if !step() {
		return nil
	}

	return p.relist(view.Switched)
}

// relist tells the views that the active source's listing starts over, and why.
//
// The Albums tab lists it whether it shows or not. The open tab's view lists it again while it
// lists the active source.
//
// Parameters:
//   - why: why the listing starts over.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil.
func (p *Panel) relist(why view.Relist) tea.Cmd {
	return tea.Batch(p.tabs.PartsAll(view.ListingMsg{Why: why}), p.tabs.Reopen())
}

// activateSource makes another source the active one, as a view asked.
//
// That is the source a menu chose, or the one a step through the sources reaches. A source that is
// active already, or a step of none, changes nothing.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the new source, or nil.
func (p *Panel) activateSource(msg view.ActivateSourceMsg) tea.Cmd {
	switch {
	case msg.Key != "":
		return p.switchSource(func() bool { return p.sources.Choose(msg.Key) })
	case msg.Step != 0:
		return p.switchSource(func() bool { return p.sources.Step(msg.Step) })
	default:
		return nil
	}
}

// landTracks takes in the outcome of loading an album's tracks for play or add.
//
// The load sets the source's status, as a page of albums does. Either failure is logged and shows
// as a toast.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: nil, since an error toast has no timer.
func (p *Panel) landTracks(msg *active.TracksMsg) tea.Cmd {
	p.sources.Report(msg.Gen, msg.Key, msg.LoadErr)

	switch {
	case msg.LoadErr != nil && msg.Playlist:
		p.log.Warn().Err(msg.LoadErr).Str("source", msg.Key).Msg("could not load playlist")

		return p.toasts.Fail(msg.LoadErr, ask.PlaylistTitle)
	case msg.LoadErr != nil:
		p.log.Warn().Err(msg.LoadErr).Str("source", msg.Key).Msg("could not load album")

		return p.toasts.Fail(msg.LoadErr, ask.AlbumTitle)
	case msg.PlayErr != nil:
		p.log.Warn().Err(msg.PlayErr).Msg("playback command failed")

		return p.toasts.Fail(msg.PlayErr, ask.PlayTitle)
	default:
		// The album plays or joins the queue.
		return nil
	}
}
