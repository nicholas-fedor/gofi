// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// tracksSourceSet is the source set as the Tracks view lists under it.
type tracksSourceSet struct {
	// set is the source set.
	set *sourceSet
}

// The source set serves the Tracks view.
var _ tracks.Lineup = tracksSourceSet{set: nil}

// Generation returns the context and number of the source set's current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l tracksSourceSet) Generation() (context.Context, uint64) {
	return l.set.generation()
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l tracksSourceSet) Report(gen uint64, key string, err error) {
	l.set.report(gen, key, err)
}

// Tallied records how many tracks a source lists.
//
// Parameters:
//   - key: the source's key.
//   - total: the tracks it lists.
func (l tracksSourceSet) Tallied(key string, total int) {
	l.set.tallied(key, kindTracks, total)
}

// newTracksView returns the Tracks view of a model: it lists the model's sources, Favorites only
// lists the model's favorites while gofi keeps them, and it drives the model's controller.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - *tracks.State: the view, before it first opens.
func newTracksView(model *Model) *tracks.State {
	var favs func(key string) source.TrackBrowser

	if lib := model.opts.Favorites; lib != nil {
		favs = func(key string) source.TrackBrowser { return favorites.NewTrackBrowser(lib, key) }
	}

	return tracks.New(tracks.Deps{
		Lineup:    tracksSourceSet{set: model.lineup},
		Ctrl:      model.ctrl,
		Favorites: favs,
		Call:      model.call,
		Load:      model.loadItems,
		Log:       &model.log,
	})
}

// tracksSource returns the active source as the Tracks view lists it.
//
// Returns:
//   - *tracks.Source: the source, or nil when there is none.
func (m *Model) tracksSource() *tracks.Source {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	return &tracks.Source{Browser: src.Browser, Tracks: src.Tracks, Err: src.Err, Key: src.Key, Name: src.Name}
}

// openTracks opens the Tracks view on the active source.
//
// Returns:
//   - tea.Cmd: the commands for the pages the list shows, or nil.
func (m *Model) openTracks() tea.Cmd {
	return m.view.tracks.Open(m.tracksSource())
}

// drawTracksTab draws the Tracks view's panel with the source and sort pickers in its top border,
// and the source or the sort menu over it while one is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing track.
//   - vw: the TUI state, which holds the view, the source and sort menus and the marks.
//   - pal: the styles to draw with.
func drawTracksTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	look := tracks.Look{
		Favorite: vw.marks.Track,
		Menus:    tracksMenus(vw.tracks, vw, area.Width, pal),
	}
	spec := tracks.Draw(cv, area, st, vw.tracks, &look, pal)

	markSourcePicker(cv, area, &spec)

	switch {
	case vw.menu.open:
		drawSourceMenu(cv, area, sourcePickerCol(area, &spec), &vw.menu, pal)
	case vw.sort.open:
		drawSortMenu(cv, area, sortPickerCol(area, &spec), vw.sort.trackNames(), &vw.sort, pal)
	default:
		// No menu is open.
	}
}

// tracksMenus returns the pickers in the Tracks panel's top border: the source, then the order,
// or Favorites only, with their names in a wide panel. The separator takes the muted color of
// the pickers, as the 120x36 board shows it, and the sort picker the accent while its menu is
// open.
//
// Parameters:
//   - state: the Tracks view.
//   - vw: the TUI state, whose source and sort menus color their pickers while they are open.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers, or nil before the view lists a source.
func tracksMenus(state *tracks.State, vw *view, width int, pal *style.Palette) []style.Segment {
	if state.Source() == "" {
		return nil
	}

	picker := pal.Style(theme.TextMuted, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)

	order, orderStyle := trackSortLabel, picker
	if state.FavoritesOnly() {
		order = favoritesOnlyCopy
	}

	if vw.sort.open {
		orderStyle = pal.Style(theme.Accent, theme.Background, false)
	}

	menus := []style.Segment{
		sourcePicker(state.Source(), &vw.menu, pal),
		{Style: picker, Text: style.Separator},
		{Style: orderStyle, Text: order + style.MenuArrow},
	}

	if layout.Wide(width) {
		menus = slices.Insert(menus, len(menus)-1, style.Segment{Style: label, Text: sortPrefix})
		menus = slices.Insert(menus, 0, style.Segment{Style: label, Text: sourcePrefix})
	}

	return menus
}

// tracksClick hands a click to the Tracks view when it hit one of the view's rows.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Tracks view's.
func (m *Model) tracksClick(tag any) (tea.Cmd, bool) {
	return m.view.tracks.Click(tag)
}

// tracksDoubleClick hands a double-click to the Tracks view when it hit one of the view's rows.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Tracks view opens.
func (m *Model) tracksDoubleClick(tag any) (tea.Cmd, bool) {
	return m.view.tracks.DoubleClick(tag, m.tracksSource())
}

// tracksScroll hands a step of the wheel to the Tracks view when it turned over one of the
// view's rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Tracks view scrolls.
func (m *Model) tracksScroll(tag any, key string) (tea.Cmd, bool) {
	return m.view.tracks.Scroll(tag, key, m.tracksSource())
}

// trackKey handles a key press of the Tracks view: the sort menu key opens its sort menu while
// gofi keeps favorites, and the view takes the other keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) trackKey(key string) tea.Cmd {
	if key == keymap.SortMenu && m.sortAllowed() {
		m.openSort()

		return nil
	}

	cmd, _ := m.view.tracks.Key(key, m.tracksSource())

	return cmd
}
