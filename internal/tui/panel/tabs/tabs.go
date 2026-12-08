// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tabs

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Entry is one tab of the strip and the sidebar with its view.
type Entry struct {
	// View is the tab's view, or nil for a tab that shows none.
	View view.View
	// Tab is what the tab is.
	Tab view.Tab
}

// Deps is what [Tabs] routes to.
type Deps struct {
	// Covers returns the views that show in the open tab's place, which take the messages after
	// the tabs' views, or nil for none.
	Covers func() []view.View
	// Entries are the tabs, in the order of the strip and the sidebar.
	Entries []Entry
	// Open is the tab open first.
	Open view.TabNumber
}

// Tabs holds the tabs of the main panel and the one that is open, and routes to their views.
//
// The views that show in the open tab's place come after the tabs' own whenever Tabs offers a
// message to every view, so the first that takes it is a tab's view where both would.
type Tabs struct {
	// covers returns the views that show in the open tab's place.
	covers func() []view.View
	// entries are the tabs, in strip order.
	entries []Entry
	// open is the open tab of the compact and full layouts. While a view shows in its place, it
	// is the tab that view goes back to.
	open view.TabNumber
}

// New returns the tabs, with a tab open and its view not yet opened.
//
// Parameters:
//   - deps: the tabs, the tab open first and the views that show in its place.
//
// Returns:
//   - *Tabs: the tabs.
func New(deps *Deps) *Tabs {
	return &Tabs{covers: deps.Covers, entries: slices.Clone(deps.Entries), open: deps.Open}
}

// CountKind returns what the sidebar counts for each source while the open tab's view shows:
//   - the artists in the Artists view.
//   - the albums in the Albums view and an album's detail.
//   - the tracks in the Tracks view.
//   - the playlists in the Playlists view and a playlist's detail.
//
// The sidebar counts albums for the views that list no one kind, such as the Queue, Radio and
// Sources views.
//
// Returns:
//   - sourcelist.CountKind: what to count.
func (t *Tabs) CountKind() sourcelist.CountKind {
	if count := t.Spec(t.open).Tab.Count; count != 0 {
		return count
	}

	return sourcelist.CountAlbums
}

// Current returns the open tab.
//
// Returns:
//   - view.TabNumber: the tab.
func (t *Tabs) Current() view.TabNumber {
	return t.open
}

// Draw draws the panel of the open tab.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - frame: what the view's draw takes beside its own state.
//   - pal: the styles to draw with.
func (t *Tabs) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	if part := t.Spec(t.open).View; part != nil {
		part.Draw(cv, area, frame, pal)
	}
}

// Key hands a key press to the open tab's view, which takes the keys it binds and leaves the rest.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (t *Tabs) Key(key string) (tea.Cmd, bool) {
	if part := t.Spec(t.open).View; part != nil {
		return part.Key(key, "")
	}

	return nil, false
}

// Menu returns the open tab's view while it shows a menu.
//
// Returns:
//   - view.View: the view, or nil when it shows no menu.
func (t *Tabs) Menu() view.View { //nolint:ireturn // The views are of many types, held as View.
	part := t.Spec(t.open).View
	if part == nil || !part.Menu() {
		return nil
	}

	return part
}

// Msg hands a tab's view a message, such as an album to open.
//
// Parameters:
//   - tab: the tab.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the view starts, or nil.
func (t *Tabs) Msg(tab view.TabNumber, msg tea.Msg) tea.Cmd {
	part := t.Spec(tab).View
	if part == nil {
		return nil
	}

	cmd, _ := part.Update(msg)

	return cmd
}

// Open opens a tab of the compact and full layouts.
//
// Every view first closes its detail, so the Albums and Playlists keys go back to their lists. A
// view that changes readies its state as it opens, such as the Queue view, which puts its cursor
// on the playing entry.
//
// Parameters:
//   - next: the tab to open.
//
// Returns:
//   - tea.Cmd: the command the view starts as it opens, or nil.
func (t *Tabs) Open(next view.TabNumber) tea.Cmd {
	closed := t.PartsAll(view.TabKeyMsg{})

	if next == t.open {
		return closed
	}

	t.open = next

	part := t.Spec(next).View
	if part == nil {
		return closed
	}

	return tea.Batch(closed, part.Open())
}

// PartsAll hands every view a message that each may follow, such as a playback snapshot or a
// change to one of gofi's own libraries.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands the views start, such as listing the stations again, or nil.
func (t *Tabs) PartsAll(msg tea.Msg) tea.Cmd {
	parts := t.parts()
	cmds := make([]tea.Cmd, 0, len(parts))

	for _, part := range parts {
		cmd, _ := part.Update(msg)

		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

// PartsMsg offers a message to one view after another, until one takes it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took the message.
func (t *Tabs) PartsMsg(msg tea.Msg) (tea.Cmd, bool) {
	for _, part := range t.parts() {
		if cmd, ok := part.Update(msg); ok {
			return cmd, true
		}
	}

	return nil, false
}

// Reopen opens the open tab's view again when it lists the active source, as the Artists and
// Tracks views do, after a new generation started.
//
// Their listings follow the generation. After a source switch or a refresh the view starts over
// from the top, and after the listing changed behind it the view loads the rows it kept its place
// in. The other views list no source of their own.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the open view, or nil.
func (t *Tabs) Reopen() tea.Cmd {
	if spec := t.Spec(t.open); spec.View != nil && spec.Tab.Browses {
		return spec.View.Open()
	}

	return nil
}

// ResizeParts fits each view to the main panel.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - tea.Cmd: the commands the views start, such as loading pages a larger list shows, or nil.
func (t *Tabs) ResizeParts(area layout.Rect) tea.Cmd {
	parts := t.parts()
	cmds := make([]tea.Cmd, 0, len(parts))

	for _, part := range parts {
		cmds = append(cmds, part.Resize(area))
	}

	return tea.Batch(cmds...)
}

// Select makes a tab the open one without opening its view, for a caller that hands the view what
// to show itself, such as an artist's albums.
//
// Parameters:
//   - tab: the tab.
func (t *Tabs) Select(tab view.TabNumber) {
	t.open = tab
}

// Spec returns a tab with its view.
//
// Parameters:
//   - tab: the tab.
//
// Returns:
//   - Entry: the tab's entry, or the zero Entry for no tab.
func (t *Tabs) Spec(tab view.TabNumber) Entry {
	for i := range t.entries {
		if t.entries[i].Tab.Number == tab {
			return t.entries[i]
		}
	}

	return Entry{View: nil, Tab: view.Tab{}}
}

// parts returns the views the TUI runs: each tab's view, then the views that show in the open
// tab's place.
//
// Returns:
//   - []view.View: the views.
func (t *Tabs) parts() []view.View {
	var parts []view.View

	for i := range t.entries {
		if part := t.entries[i].View; part != nil {
			parts = append(parts, part)
		}
	}

	if t.covers != nil {
		parts = append(parts, t.covers()...)
	}

	return parts
}
