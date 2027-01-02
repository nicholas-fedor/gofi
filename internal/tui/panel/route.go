// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Art returns the art tiles of the view the main panel shows in its area.
//
// Parameters:
//   - area: the main panel.
//
// Returns:
//   - []artwork.Want: the tiles, or nil when the main panel shows none.
func (p *Panel) Art(area layout.Rect) []artwork.Want {
	part := p.cover.ShownPart()
	if part == nil {
		return nil
	}

	return part.Art(area)
}

// CloseMenus closes the Add to playlist menu and the context menu. The views' menus close as a
// layout without the main panel resizes them.
func (p *Panel) CloseMenus() {
	p.addTo.Close()
	p.context.Close()
}

// HelpAllowed reports whether the help key opens the help overlay.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether the layout browses and no menu, remove dialog, search input, or settings field
//     takes the key.
func (p *Panel) HelpAllowed(width, height int) bool {
	return layout.Browses(layout.For(width, height)) && !p.cover.MenuOpen() &&
		!p.cover.Search().Typing() && p.typingPart(layout.For(width, height)) == nil
}

// MenuClick hands a click to an open menu.
//
// The open tab's view takes every click while it shows a menu. A click on an entry of the context
// menu chooses it. A click outside any other menu closes it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether a menu took the click, which then goes no further.
func (p *Panel) MenuClick(tag any) (tea.Cmd, bool) {
	if part := p.cover.Menu(); part != nil {
		cmd, _ := part.Click(tag)

		return cmd, true
	}

	if item, chosen := p.context.Click(tag); chosen {
		return p.choose(&item, p.contextPress), true
	}

	if p.outsideMenu(tag) {
		p.CloseMenus()

		return nil, true
	}

	return nil, p.context.Holds(tag)
}

// MenuHover hands the zone under the pointer to the open menu.
//
// The menu puts its cursor on the entry there, so the entry a click would choose shows highlighted.
// That is the menu of the open tab's view, the Add to playlist menu, or the context menu. A zone
// that is no entry of it changes nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (p *Panel) MenuHover(tag any) {
	if part := p.cover.Menu(); part != nil {
		if follows, ok := part.(Hoverer); ok {
			follows.Hover(tag)
		}

		return
	}

	p.addTo.Hover(tag)
	p.context.Hover(tag)
}

// MenuKey hands a key press to the open menu, which takes every key. That is one of the open tab's
// view, the Add to playlist menu, or the context menu. A view's menu and the context menu leave the
// quit keys to the global keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether a menu was open to take the key.
func (p *Panel) MenuKey(key string) (tea.Cmd, bool) {
	if part := p.cover.Menu(); part != nil {
		return part.Key(key, "")
	}

	switch {
	case p.addTo.Showing():
		return p.addTo.Key(key), true
	case p.context.Showing() && !keymap.Quits(key):
		if item, chosen := p.context.Key(key); chosen {
			return p.choose(&item, p.contextPress), true
		}

		return nil, true
	default:
		return nil, false
	}
}

// MenuScroll hands a step of the wheel to an open menu.
//
// The open tab's view takes every step while it shows a menu. The context menu moves its cursor
// for a step over it. While the Add to playlist menu or the context menu is open, a step outside it
// goes nowhere.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for no zone.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether a menu took or dropped the step, which then goes no further.
func (p *Panel) MenuScroll(tag any, key string) (tea.Cmd, bool) {
	if part := p.cover.Menu(); part != nil {
		cmd, _ := part.Scroll(tag, key)

		return cmd, true
	}

	if p.context.Holds(tag) {
		p.context.Scroll(key)

		return nil, true
	}

	return nil, p.outsideMenu(tag)
}

// AddToScroll moves the Add to playlist menu's cursor for a step of the wheel over the menu.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for no zone.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is the menu's.
func (p *Panel) AddToScroll(tag any, key string) (tea.Cmd, bool) {
	if !p.addTo.Holds(tag) {
		return nil, false
	}

	cmd, _ := p.MenuKey(key)

	return cmd, true
}

// Pointers returns the views the pointer acts on, in the order a click, a double-click, or a step
// of the wheel is offered to them.
//
// The open tab's view comes first. It is the only view that does, because the views share types of
// zones, such as the source picker's.
//
// The order matters where two views draw zones of one type, such as the cards of the Albums and
// Playlists views. A view that takes such a zone only while it shows comes after the one that
// always takes it.
//
// Returns:
//   - []view.Pointer: the views.
func (p *Panel) Pointers() []view.Pointer {
	var part []view.Pointer

	if open := p.tabs.Spec(p.tabs.Current()).View; open != nil {
		part = append(part, open)
	}

	if p.cover.NowPlaying().Showing() {
		part = append(part, p.cover.NowPlaying())
	}

	part = append(part, p.cover.Search())

	if settings := p.cover.Settings(); settings != nil {
		part = append(part, settings)
	}

	return part
}

// TakesKeys reports whether the main panel takes the keys over the other panels of the full layout.
// It does while the Search view shows, a menu is open, or a field of a view has the focus.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether the main panel takes the keys.
func (p *Panel) TakesKeys(width, height int) bool {
	return p.cover.Search().Showing() || p.cover.MenuOpen() || p.typingPart(layout.For(width, height)) != nil
}

// Typed hands a key press or pasted text to the view that types.
//
// Parameters:
//   - msg: the message.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the view starts, or nil.
//   - bool: whether a view took the message.
func (p *Panel) Typed(msg tea.Msg, width, height int) (tea.Cmd, bool) {
	part := p.typingPart(layout.For(width, height))
	if part == nil {
		return nil, false
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return part.Key(msg.String(), msg.Text)
	case tea.PasteMsg:
		return part.Update(msg)
	default:
		return nil, false
	}
}

// outsideMenu reports whether a menu is open and a zone belongs to neither the Add to playlist
// menu nor the context menu. The pointer on such a zone goes no further than the menu.
//
// Parameters:
//   - tag: the tag of the zone, or nil for no zone.
//
// Returns:
//   - bool: whether it is.
func (p *Panel) outsideMenu(tag any) bool {
	return p.cover.MenuOpen() && !p.addTo.Holds(tag) && !p.context.Holds(tag)
}

// typingPart returns the view a field of which has the focus, in a layout that draws the main
// panel. That is the Settings view while it is open, or else the open tab's view while no view
// shows in the tab's place.
//
// Parameters:
//   - mode: the layout the terminal shows.
//
// Returns:
//   - view.View: the view, or nil when no view types.
//
//nolint:ireturn // The views are of many types, held as View.
func (p *Panel) typingPart(mode layout.Mode) view.View {
	if !layout.Browses(mode) {
		return nil
	}

	var part view.View

	switch {
	case p.cover.Settings() != nil:
		part = p.cover.Settings()
	case !p.cover.TabHidden():
		part = p.tabs.Spec(p.tabs.Current()).View
	default:
	}

	if part == nil || !part.Typing() {
		return nil
	}

	return part
}
