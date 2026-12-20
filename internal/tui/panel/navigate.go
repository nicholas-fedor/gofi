// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// GoTo opens a view of the compact and full layouts from wherever the main panel shows, as the
// view's number key does.
//
// Before the view opens, the search stops. The Now playing and Settings views close, and a theme
// preview is put back.
//
// Parameters:
//   - next: the view to open.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (p *Panel) GoTo(next view.TabNumber) tea.Cmd {
	p.cover.LeaveSearch()
	p.cover.CloseCovers()

	return p.tabs.Open(next)
}

// Navigate takes the views' asks to show another place.
//
// Those are the artist a search found or a favorite names, the way back from an artist's albums, a
// favorite album, another active source, and a refresh of the active source. They are also a tab,
// a source's card in the Sources view, and a section of the Settings view. It also takes the
// changes the Sources view made to the source list.
//
// Parameters:
//   - msg: the message.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the move starts, or nil.
//   - bool: whether the message was such an ask.
func (p *Panel) Navigate(msg tea.Msg, width, height int) (tea.Cmd, bool) {
	if cmd, ok := p.openPlace(msg, width, height); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case view.CloseArtistMsg:
		return p.leaveArtist(), true
	case view.ActivateSourceMsg:
		return p.activateSource(msg), true
	case view.RefreshMsg:
		return p.RefreshSource(), true
	case view.SourcesChangedMsg:
		return p.sourcesChanged(msg), true
	default:
		return nil, false
	}
}

// openPlace takes the views' asks to open a place: an artist's albums, an album, a tab, a source's
// card in the Sources view, or a section of the Settings view.
//
// Parameters:
//   - msg: the message.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the place starts as it opens, or nil.
//   - bool: whether the message was such an ask.
func (p *Panel) openPlace(msg tea.Msg, width, height int) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case view.OpenArtistMsg:
		cmd, _ := p.OpenArtist(&msg.Artist)

		return cmd, true
	case view.OpenAlbumMsg:
		cmd, _ := p.OpenAlbum(&msg)

		return cmd, true
	case view.OpenTabMsg:
		return p.GoTo(msg.Tab), true
	case view.FocusSourceMsg:
		return tea.Batch(p.GoTo(view.TabSources), p.tabs.Msg(view.TabSources, msg)), true
	case view.OpenSettingsMsg:
		return p.cover.OpenSettingsOn(msg.Section, width, height), true
	case view.OpenLogMsg:
		return p.cover.OpenLog(msg.Failure, width, height), true
	default:
		return nil, false
	}
}

// PickSource lists a source of the sidebar, as a click on its row does.
//
// A source that keeps playlists alone, such as YouTube, opens the Playlists view on it, and so does
// any source that keeps playlists while that view shows. Any other source becomes the active
// source, and the Albums tab opens on it in place of the Playlists view.
//
// Parameters:
//   - index: the source's place in the sidebar.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil.
func (p *Panel) PickSource(index int) tea.Cmd {
	all := p.follower.All()
	if index < 0 || index >= len(all) {
		return nil
	}

	src := &all[index]
	shown := p.tabs.Current() == view.TabPlaylists && !p.cover.TabHidden()

	switch {
	case src.Lists != nil && (src.PlaylistsOnly || shown):
		return tea.Batch(p.GoTo(view.TabPlaylists), p.lists.Choose(src.Key))
	case shown:
		return tea.Batch(p.GoTo(view.TabAlbums), p.switchSource(func() bool { return p.sources.Choose(src.Key) }))
	default:
		return p.switchSource(func() bool { return p.sources.Choose(src.Key) })
	}
}

// OpenList opens the detail of one of gofi's built-in lists on the Playlists view, as its row in
// the sidebar does.
//
// Parameters:
//   - ref: [library.FavoritesRef] or [library.RecentRef].
//
// Returns:
//   - tea.Cmd: the commands for the listing's pages and the list's tracks, or nil.
func (p *Panel) OpenList(ref string) tea.Cmd {
	return tea.Batch(p.GoTo(view.TabPlaylists), p.lists.OpenBuiltin(ref))
}

// TakeListing lists the sources as the registry lists them now. A removed active source makes the
// first one active, and the views list it. An active source that stays and lists in other orders
// than before, as a server does once gofi has a copy of its listings, is listed again in place.
// Its views then offer the new orders.
//
// Parameters:
//   - msg: the registry's listing.
//
// Returns:
//   - tea.Cmd: the listing of the active source, or nil when it stays as it was.
func (p *Panel) TakeListing(msg *ask.ListedMsg) tea.Cmd {
	before, listed := p.sources.Active()

	if p.sources.Take(&msg.Listing) {
		return p.sourcesChanged(view.SourcesChangedMsg{Switched: true})
	}

	after, _ := p.sources.Active()
	offered, offers := before.Sorting(), after.Sorting()

	if !listed || offered.Equal(&offers) {
		return nil
	}

	return p.RelistChanged(after.Key)
}

// sourcesChanged takes in a change the Sources view made to the source list.
//
// The search uses the new list from its next query. When the active source was removed, the album
// detail of one of its albums closes and its artist filters nothing more. The source that took its
// place is listed with every album.
//
// Parameters:
//   - msg: the change.
//
// Returns:
//   - tea.Cmd: the commands for the new active source's first pages, or nil.
func (p *Panel) sourcesChanged(msg view.SourcesChangedMsg) tea.Cmd {
	if !msg.Switched {
		return nil
	}

	return p.relist(view.Switched)
}
