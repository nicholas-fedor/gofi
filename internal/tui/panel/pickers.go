// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Sources is the source side of a tab's pickers: the sources its source menu offers, the one the
// tab lists, and what a pick or a step does.
type Sources interface {
	// Choices returns the sources the source menu offers, in order.
	Choices() []sourcelist.Choice
	// Listed returns the key of the source the tab lists, or "" for none.
	Listed() string
	// Choose returns the command that lists the source with key.
	Choose(key string) tea.Cmd
	// Step returns the command that lists the source by places after the listed one, or before
	// it for a negative by.
	Step(by int) tea.Cmd
}

// Sorts is the sort side of a tab's pickers: the sort menu's entries, the one in use, and what a
// choice does.
type Sorts interface {
	// Names returns the sort menu's entries, in order, or nil while the menu has nothing to
	// offer.
	Names() []string
	// InUse returns the entry the tab lists in.
	InUse() int
	// Rule returns the entry a rule shows above, or 0 for none.
	Rule() int
	// Sort returns the command that lists in the entry at.
	Sort(at int) tea.Cmd
}

// ActiveSources is the source side of the pickers of a tab that lists the active source. Its
// source menu offers the lineup's sources, and a pick or a step asks the TUI for another active
// source.
type ActiveSources struct {
	// Lineup holds the sources and the active one.
	Lineup Catalog
}

// Pickers is the source and sort pickers in the top border of a tab that lists a source, with
// the menu one of them shows. It holds no lock, so only the update loop may use it.
type Pickers struct {
	// sources is the source side.
	sources Sources
	// sorts is the sort side, or nil for a tab with the source picker alone.
	sorts Sorts
	// bar holds the menu that shows and its cursor.
	bar menu.Bar
}

// The active sources serve the pickers.
var _ Sources = ActiveSources{Lineup: nil}

// Choices returns the lineup's sources, as a source menu offers them.
//
// Returns:
//   - []sourcelist.Choice: the sources.
func (a ActiveSources) Choices() []sourcelist.Choice {
	return a.Lineup.Choices()
}

// Choose returns the command that asks the TUI to make a source the active one.
//
// Parameters:
//   - key: the source.
//
// Returns:
//   - tea.Cmd: the command, whose message is an [ActivateSourceMsg].
func (ActiveSources) Choose(key string) tea.Cmd {
	return func() tea.Msg { return ActivateSourceMsg{Key: key, Step: 0} }
}

// Listed returns the key of the active source.
//
// Returns:
//   - string: the key, or "" while there is none.
func (a ActiveSources) Listed() string {
	src, _ := a.Lineup.Active()

	return src.Key
}

// Step returns the command that asks the TUI to make the source by places after the active one
// active.
//
// Parameters:
//   - by: the places, negative for a source before the active one.
//
// Returns:
//   - tea.Cmd: the command, whose message is an [ActivateSourceMsg].
func (ActiveSources) Step(by int) tea.Cmd {
	return func() tea.Msg { return ActivateSourceMsg{Key: "", Step: by} }
}

// NewPickers returns a tab's pickers with no menu showing.
//
// Parameters:
//   - sources: the source side.
//   - sorts: the sort side, or nil for a tab with the source picker alone.
//
// Returns:
//   - Pickers: the pickers.
func NewPickers(sources Sources, sorts Sorts) Pickers {
	return Pickers{sources: sources, sorts: sorts, bar: menu.Bar{}}
}

// Click acts on a click. While a menu shows, it takes every click: one on an entry chooses it, as
// enter does with the cursor on it, one on the menu's box does nothing, and one anywhere else
// closes the menu. Otherwise a click on a picker opens its menu, as its key does.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: what an entry chosen starts, or nil.
//   - bool: whether the click is the pickers'.
func (p *Pickers) Click(tag any) (tea.Cmd, bool) {
	if p.Menu() {
		return p.menuClick(tag), true
	}

	zone, ok := tag.(menu.PickerZone)
	if !ok || (zone.Menu == menu.Sorts && p.sorts == nil) {
		return nil, false
	}

	p.open(zone.Menu)

	return nil, true
}

// Close closes the menu that shows.
func (p *Pickers) Close() {
	p.bar.Close()
}

// Draw marks the pickers in the panel's top border and draws the open menu over the panel. The
// sort picker takes clicks while its menu has something to offer.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//   - pal: the styles to draw with.
func (p *Pickers) Draw(cv *canvas.Canvas, area *layout.Rect, menus []style.Segment, pal *style.Palette) {
	if p.sortNames() == nil {
		menu.MarkSourcePicker(cv, area, menus)
	} else {
		menu.MarkPickers(cv, area, menus)
	}

	rule := 0
	if p.sorts != nil {
		rule = p.sorts.Rule()
	}

	p.bar.Draw(cv, area, menus, p.rows(pal), rule, pal)
}

// Key acts on a key press. While a menu shows, the menu takes every key but the quit keys: the
// list keys move its cursor, enter chooses the entry under it, esc closes it, and the other
// picker's key opens the other menu. Otherwise [ and ] step through the sources, ctrl+s opens the
// source menu, and ctrl+o opens the sort menu while it has something to offer.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key is the pickers'.
func (p *Pickers) Key(key string) (tea.Cmd, bool) {
	if p.Menu() {
		return p.menuKey(key)
	}

	switch key {
	case keymap.PrevSource:
		return p.sources.Step(-1), true
	case keymap.NextSource:
		return p.sources.Step(1), true
	case keymap.SourceMenu:
		p.open(menu.Sources)

		return nil, true
	case keymap.SortMenu:
		if p.sorts == nil {
			return nil, false
		}

		p.open(menu.Sorts)

		return nil, true
	default:
		return nil, false
	}
}

// Menu reports whether a menu shows.
//
// Returns:
//   - bool: whether the source or the sort menu shows.
func (p *Pickers) Menu() bool {
	return p.bar.Showing() != menu.None
}

// Scroll acts on a step of the wheel while a menu shows: over the menu it moves the menu's
// cursor, as the arrow keys do, and elsewhere it does nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for no zone.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: whether a menu shows, which takes every step.
func (p *Pickers) Scroll(tag any, key string) (tea.Cmd, bool) {
	if !p.Menu() {
		return nil, false
	}

	if inMenu(tag) {
		p.bar.Key(key, p.entries())
	}

	return nil, true
}

// Segments returns the pickers in the panel's top border, with the open menu's picker in the
// accent. A wide panel labels them.
//
// Parameters:
//   - source: the source picker's text, such as the name of the source listed.
//   - order: the sort picker's text, or "" for a tab with the source picker alone.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers.
func (p *Pickers) Segments(source, order string, width int, pal *style.Palette) []style.Segment {
	return p.bar.Segments(source, order, width, pal)
}

// choose acts on an entry chosen in a menu: a source lists that source, and an order lists in it.
//
// Parameters:
//   - open: the menu the entry was chosen in.
//   - at: the entry.
//
// Returns:
//   - tea.Cmd: the command the choice starts, or nil.
func (p *Pickers) choose(open menu.Which, at int) tea.Cmd {
	if open == menu.Sorts {
		return p.sorts.Sort(at)
	}

	choices := p.sources.Choices()
	if at >= len(choices) {
		return nil
	}

	return p.sources.Choose(choices[at].Key)
}

// entries returns how many entries the open menu lists.
//
// Returns:
//   - int: the entries.
func (p *Pickers) entries() int {
	if p.bar.Showing() == menu.Sorts {
		return len(p.sortNames())
	}

	return len(p.sources.Choices())
}

// menuClick acts on a click while a menu shows.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: what the entry chosen starts, or nil.
func (p *Pickers) menuClick(tag any) tea.Cmd {
	switch zone := tag.(type) {
	case menu.ItemZone:
		open, entries := p.bar.Showing(), p.entries()

		p.bar.Point(zone.Index)

		at, _ := p.bar.Key(keymap.Enter, entries)
		if at < 0 {
			return nil
		}

		return p.choose(open, at)
	case menu.BoxZone:
		return nil
	default:
		p.bar.Close()

		return nil
	}
}

// menuKey acts on a key press while a menu shows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command an entry chosen starts, or nil.
//   - bool: whether the menu took the key, which it does for every key but the quit keys.
func (p *Pickers) menuKey(key string) (tea.Cmd, bool) {
	open := p.bar.Showing()

	switch {
	case key == keymap.SortMenu && open == menu.Sources && p.sorts != nil:
		p.open(menu.Sorts)

		return nil, true
	case key == keymap.SourceMenu && open == menu.Sorts:
		p.open(menu.Sources)

		return nil, true
	default:
		// The open menu acts on the key.
	}

	at, ok := p.bar.Key(key, p.entries())
	if at < 0 {
		return nil, ok
	}

	return p.choose(open, at), true
}

// open shows a picker's menu with the cursor on the entry in use: the listed source, or the order
// the tab lists in. A sort menu with nothing to offer stays closed.
//
// Parameters:
//   - which: the picker.
func (p *Pickers) open(which menu.Which) {
	if which == menu.Sorts {
		if p.sortNames() != nil {
			p.bar.Open(menu.Sorts, p.sorts.InUse())
		}

		return
	}

	listed := p.sources.Listed()
	at := slices.IndexFunc(p.sources.Choices(), func(choice sourcelist.Choice) bool { return choice.Key == listed })

	p.bar.Open(menu.Sources, at)
}

// rows returns the open menu's entries as the menu draws them: each source with its status and
// count, or the orders.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []menu.Row: the rows, or nil while no menu shows.
func (p *Pickers) rows(pal *style.Palette) []menu.Row {
	switch p.bar.Showing() {
	case menu.Sources:
		choices := p.sources.Choices()
		rows := make([]menu.Row, 0, len(choices))

		for i := range choices {
			choice := &choices[i]

			rows = append(rows, sourcecard.MenuRow(choice.Name, choice.Status, choice.Count, choice.Counted, pal))
		}

		return rows
	case menu.Sorts:
		return menu.SortRows(p.sortNames(), pal)
	default:
		return nil
	}
}

// sortNames returns the sort menu's entries.
//
// Returns:
//   - []string: the entries, or nil for a tab without a sort menu or while it has nothing to
//     offer.
func (p *Pickers) sortNames() []string {
	if p.sorts == nil {
		return nil
	}

	return p.sorts.Names()
}

// inMenu reports whether a zone belongs to the open menu: its entries and its box.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: true for the menu's box and its entries.
func inMenu(tag any) bool {
	switch tag.(type) {
	case menu.ItemZone, menu.BoxZone:
		return true
	default:
		return false
	}
}
