// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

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
	for _, each := range panelview.AllTabs() {
		if key == each.Key() {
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

	switch key {
	case keymap.Favorite:
		return m.toggleFavorite()
	case keymap.AddTo, keymap.AddToShift:
		return m.openAddTo()
	default:
		return nil
	}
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
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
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
// new generation, which cancels the requests made for the source before it. The views drop what
// only means something to the source before it, such as the artist filter and the album detail.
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

	return m.relist(panelview.Switched)
}

// relist tells the views that the active source's listing starts over, and why. The Albums tab
// lists it whether it shows or not. The open tab's part lists it again while it lists the active
// source.
//
// Parameters:
//   - why: why the listing starts over.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil.
func (m *Model) relist(why panelview.Relist) tea.Cmd {
	return tea.Batch(m.view.partsAll(panelview.ListingMsg{Why: why}), m.reopenTab())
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
func (m *Model) activateSource(msg panelview.ActivateSourceMsg) tea.Cmd {
	switch {
	case msg.Key != "":
		return m.switchSource(func() bool { return m.lineup.Choose(msg.Key) })
	case msg.Step != 0:
		return m.switchSource(func() bool { return m.lineup.Step(msg.Step) })
	default:
		return nil
	}
}

// refreshSource drops what the active source's browser keeps and lists the source again from its
// first album, with the artist filter kept. The Playlists view takes the key for its own source
// while it shows. The refresh starts a new generation, which cancels the requests made before it,
// so their pages never land. It is how a listing that failed to load is asked for again. An open
// album detail loads its tracks again too. The Artists or Tracks view, while it shows, lists the
// source again from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the album's tracks, or nil when there is no
//     source.
func (m *Model) refreshSource() tea.Cmd {
	m.lineup.Refresh()

	return m.relist(panelview.Refreshed)
}

// reopenTab lists the active source again in the open Artists view, or opens the open tab's part
// again when it lists the active source, as the Tracks view does, after a source switch or a
// refresh started a new generation. Their listings follow the generation, so the view starts over
// from the top. The other views list no source of their own.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the open view, or nil.
func (m *Model) reopenTab() tea.Cmd {
	if spec := m.view.spec(m.view.tab); spec.part != nil && spec.tab.Browses {
		return spec.part.Open()
	}

	return nil
}
