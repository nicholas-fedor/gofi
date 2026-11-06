// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// albumAction is what to do with the tracks of an album once they have loaded, such as playing them
// in place of the queue.
type albumAction func(ctx context.Context, ctrl Controls, items []playback.Item) error

// browse handles the keys of the compact and full layouts:
//   - the view keys.
//   - the search and find keys.
//   - the keys that change the source.
//   - the favorite and add to playlist keys, which act on the row under the cursor.
//   - the keys of the open view.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) browse(key string) tea.Cmd {
	for _, each := range tabs() {
		if key == each.key() {
			return m.openTab(each)
		}
	}

	if key == keymap.Search {
		m.openSearch()

		return nil
	}

	if key == keymap.Find && m.openFind() {
		return nil
	}

	if cmd, ok := m.sourceKey(key); ok {
		return cmd
	}

	switch key {
	case keymap.Favorite:
		return m.toggleFavorite()
	case keymap.AddTo, keymap.AddToShift:
		return m.openAddTo()
	default:
		return m.tabKey(key)
	}
}

// sourceKey hands the keys that change the source the open view lists to that view's tab. On the
// Albums and Artists views they change the active source. On the Playlists view they change the
// view's own source. A tab's part takes them as its own keys, and the other views list no source
// and take none of them.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil.
//   - bool: whether the key changes the source on the open view.
func (m *Model) sourceKey(key string) (tea.Cmd, bool) {
	if sourceKey := m.view.spec(m.view.tab).sourceKey; sourceKey != nil {
		return sourceKey(m, key)
	}

	return nil, false
}

// activeSourceKey handles the keys that change the active source on the Albums and Artists
// views. [ and ] switch to the source before or after it. The source menu key opens the source
// menu over the panel's source picker. The album detail, which has no source picker, takes [ and ]
// but leaves the source menu key.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil.
//   - bool: whether the key changes the active source.
func (m *Model) activeSourceKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.PrevSource:
		return m.switchSource(m.lineup.previous), true
	case keymap.NextSource:
		return m.switchSource(m.lineup.next), true
	case keymap.SourceMenu:
		if m.view.detail != nil {
			return nil, false
		}

		m.openMenu()

		return nil, true
	default:
		return nil, false
	}
}

// playlistSourceKey handles the keys that change the Playlists view's source. [ and ] switch to the
// source before or after it in its source menu's order. The source menu key opens the menu, but not
// while a playlist's detail shows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil.
//   - bool: whether the key changes the source.
func (m *Model) playlistSourceKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.PrevSource:
		return m.view.lists.Step(-1), true
	case keymap.NextSource:
		return m.view.lists.Step(1), true
	case keymap.SourceMenu:
		if m.view.lists.Detailed() {
			return nil, false
		}

		m.openMenu()

		return nil, true
	default:
		return nil, false
	}
}

// loadAlbum loads the tracks of an album from its source and hands them to fn, outside the update
// loop. The work runs under the root context rather than the source's generation, so switching
// source does not cancel it. The outcome comes back as a tracksMsg carrying the source and the
// generation the key was pressed in. That way the load sets the source's status.
//
// Parameters:
//   - src: the album's source.
//   - ref: the Ref of the album.
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) loadAlbum(src *source.Connection, ref string, fn albumAction) tea.Cmd {
	_, gen := m.lineup.generation()
	browser, key, ctrl := src.Browser, src.Key, m.ctrl

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := source.AlbumItems(ctx, browser, ref)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: false}
		}

		return tracksMsg{loadErr: nil, playErr: fn(ctx, ctrl, items), key: key, gen: gen, playlist: false}
	})
}

// loadItems loads the tracks of what a key acts on with items and hands them to act. It runs
// outside the update loop, as the load of an album's tracks does. The outcome comes back as a
// tracksMsg for the source with key in generation gen, so the load sets the source's status.
//
// Parameters:
//   - key: the key of the source the tracks come from.
//   - gen: the generation the key was pressed in.
//   - items: loads the tracks as queue items.
//   - act: hands the items to the controller.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) loadItems(
	key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
	act func(ctx context.Context, items []playback.Item) error,
) tea.Cmd {
	return m.run(func(ctx context.Context) tea.Msg {
		loaded, err := items(ctx)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: false}
		}

		return tracksMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen, playlist: false}
	})
}

// switchSource makes another source active and lists it from its first album. While the Artists or
// Tracks view shows, it also lists the source from its first artist or track. The switch starts a
// new generation, which cancels the requests made for the source before it. It drops the artist
// filter and closes the album detail, whose Refs only mean something to the source before it.
//
// Parameters:
//   - step: the move to the other source, such as the one to the source after the active one. It
//     reports whether the active source changed.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil when there is no other
//     source.
func (m *Model) switchSource(step func() bool) tea.Cmd {
	if !step() {
		return nil
	}

	m.view.albums.Filter(albumsview.Artist{Ref: "", Name: ""})

	m.view.detail = nil
	m.view.albums.Show()

	return tea.Batch(m.view.albums.Load(), m.reopenTab())
}

// activateSource makes another source the active one, as a view asked: the source a menu chose,
// or the one a step through the sources reaches. A source that is active already, or a step of
// none, changes nothing.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the new source, or nil.
func (m *Model) activateSource(msg tuiview.ActivateSourceMsg) tea.Cmd {
	switch {
	case msg.Key != "":
		return m.switchSource(func() bool { return m.lineup.choose(msg.Key) })
	case msg.Step != 0:
		return m.switchSource(func() bool { return m.lineup.step(msg.Step) })
	default:
		return nil
	}
}

// refreshSource drops what the active source's browser keeps and lists the source again from its
// first album, with the artist filter kept. While the Playlists view shows, it refreshes that
// view's source instead. The refresh starts a new generation, which cancels the requests made
// before it, so their pages never land. It is how a listing that failed to load is asked for again.
// An open album detail loads its tracks again too. The Artists or Tracks view, while it shows,
// lists the source again from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the album's tracks, or nil when there is no
//     source.
func (m *Model) refreshSource() tea.Cmd {
	if m.view.tab == tabPlaylists && !tabHidden(&m.view) {
		return m.view.lists.Refresh()
	}

	m.lineup.refresh()
	m.view.albums.Show()

	return tea.Batch(m.view.albums.Load(), m.reloadDetail(), m.reopenTab())
}

// playAll replaces the queue with items and plays the first.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to play.
//
// Returns:
//   - error: the controller's refusal.
func playAll(ctx context.Context, ctrl Controls, items []playback.Item) error {
	err := ctrl.Play(ctx, items, 0)
	if err != nil {
		return fmt.Errorf("play: %w", err)
	}

	return nil
}

// addAll appends items to the queue.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to add.
//
// Returns:
//   - error: the controller's refusal.
func addAll(ctx context.Context, ctrl Controls, items []playback.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}
