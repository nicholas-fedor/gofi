// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// LibraryChanged follows a change to one of gofi's own libraries, made through the TUI or by a
// command.
//
// After a change to the favorites, the views mark their rows again. Every view hears of the
// change, so the views that list the library list it again.
//
// Parameters:
//   - kind: the library that changed.
//
// Returns:
//   - tea.Cmd: the commands that list it again, or nil.
func (p *Panel) LibraryChanged(kind changes.Kind) tea.Cmd {
	if kind == changes.KindFavorites {
		p.marks.Changed()
	}

	return p.tabs.PartsAll(ask.ChangedMsg{Kind: kind})
}

// Lists takes the outcomes that come back to the views' lists: a load of tracks for play or add,
// the favorites' answers for the marks, and the outcome of the favorite key.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
func (p *Panel) Lists(msg tea.Msg) tea.Cmd {
	if loaded, ok := msg.(active.TracksMsg); ok {
		return p.landTracks(&loaded)
	}

	if p.marks.Update(msg) {
		return nil
	}

	cmd, _ := p.favorites.Land(msg)

	return cmd
}

// LoadMarks asks the favorites two questions.
//
// It asks which of the rows the view the main panel shows holds are favorites, for the rows not
// asked about yet. The rows of the views out of sight are asked about once they show. It also asks
// whether the current item is one, when that was not asked yet.
//
// Parameters:
//   - st: the playback state, whose current item it asks about.
//
// Returns:
//   - tea.Cmd: the questions, or nil when gofi keeps no favorites or nothing is left to ask.
func (p *Panel) LoadMarks(st *playback.State) tea.Cmd {
	if p.lookup == nil {
		return nil
	}

	return tea.Batch(p.marks.Ask(p.lookup, p.marked(), p.run), p.marks.AskPlaying(p.lookup, st, p.run))
}

// FavoritePlaying marks what plays as a favorite, or unmarks it, as the favorite key does in the
// Now playing view.
//
// Parameters:
//   - st: the playback state, for what plays.
//
// Returns:
//   - tea.Cmd: the change, or nil while nothing is current or gofi keeps no favorites.
func (p *Panel) FavoritePlaying(st *playback.State) tea.Cmd {
	row, ok := view.PlayingRow(st)
	if !ok {
		return nil
	}

	return p.favor([]view.Row{row})
}

// actionRows returns the rows of the view the main panel shows that the shared keys act on: the
// rows the user picked, or else the row under the cursor, which is the current item while the Now
// playing view shows it, a match of the Search view, or a row of the open tab.
//
// Returns:
//   - []view.Row: the rows, or none while the cursor is on no row the keys act on.
func (p *Panel) actionRows() []view.Row {
	part := p.cover.ShownPart()
	if part == nil {
		return nil
	}

	if picking, ok := part.(selector); ok {
		if picked := picking.Picked(); len(picked) > 0 {
			return picked
		}
	}

	row, ok := part.Focused()
	if !ok {
		return nil
	}

	return []view.Row{row}
}

// favor marks a row as a favorite, or unmarks it when it is one. Several rows are marked together,
// or unmarked together when each is a favorite.
//
// Parameters:
//   - rows: the row, or the rows the user picked.
//
// Returns:
//   - tea.Cmd: the change, or nil while gofi keeps no favorites.
func (p *Panel) favor(rows []view.Row) tea.Cmd {
	if len(rows) == 1 {
		sub := rows[0].Subject()

		return p.favorites.Toggle(&sub, rows[0].Found)
	}

	subs := make([]favorites.Subject, 0, len(rows))
	for i := range rows {
		subs = append(subs, rows[i].Subject())
	}

	return p.favorites.ToggleAll(subs)
}

// marked returns the keys of the rows the view the main panel shows holds that show a favorite's
// mark, as the view's [view.View.Marked] gives them.
//
// Returns:
//   - []favorites.Key: the keys, perhaps with some twice, or none while no view shows.
func (p *Panel) marked() []favorites.Key {
	part := p.cover.ShownPart()
	if part == nil {
		return nil
	}

	return part.Marked(nil)
}

// openAddTo opens the Add to playlist menu for the rows the user picked, or the row under the
// cursor, as the add to playlist key does.
//
// Returns:
//   - tea.Cmd: the listing of the playlists, the toast's timer, or nil while the cursor is on no
//     row.
func (p *Panel) openAddTo() tea.Cmd {
	return p.addTo.Open(p.actionRows())
}

// toggleFavorite marks the rows the user picked, or the row under the cursor, as favorites, or
// unmarks them, as the favorite key does.
//
// Returns:
//   - tea.Cmd: the change, or nil while gofi keeps no favorites or the cursor is on no row.
func (p *Panel) toggleFavorite() tea.Cmd {
	rows := p.actionRows()
	if len(rows) == 0 {
		return nil
	}

	return p.favor(rows)
}
