// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Sources is the source side of a tab's pickers. It gives the sources its source menu offers, the
// one the tab lists, and what a pick or a step does.
type Sources interface {
	// Choices returns the sources the source menu offers, in order, each as its entry draws.
	Choices() []SourceEntry
	// Listed returns the key of the source the tab lists, or "" for none.
	Listed() string
	// Choose returns the command that lists the source with key.
	Choose(key string) tea.Cmd
	// Step returns the command that lists the source by places after the listed one, or before it
	// for a negative by.
	Step(by int) tea.Cmd
}

// Favorites is the Favorites only filter a tab's top border turns on and off after its pickers.
type Favorites interface {
	// Offered reports whether the tab offers the filter now.
	Offered() bool
	// On reports whether the filter applies.
	On() bool
	// Toggle turns the filter on or off.
	Toggle() tea.Cmd
}

// Sorts is the sort side of a tab's pickers. It gives the sort menu's entries, the one in use, and
// what a choice does.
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

// Pickers is the source and sort pickers in the top border of a tab that lists a source, with the
// menu one of them shows. It holds no lock, so only the update loop may use it.
type Pickers struct {
	// sources is the source side.
	sources Sources
	// sorts is the sort side, or nil for a tab with the source picker alone.
	sorts Sorts
	// favorites is the Favorites only filter, or nil for a tab without it.
	favorites Favorites
	// bar holds the menu that shows and its cursor.
	bar bar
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
	return Pickers{sources: sources, sorts: sorts, favorites: nil, bar: bar{}}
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
		markSourcePicker(cv, area, menus)
	} else {
		markPickers(cv, area, menus)
	}

	if p.offersFavorites() {
		markFavorites(cv, area, menus)
	}

	rule := 0
	if p.sorts != nil {
		rule = p.sorts.Rule()
	}

	p.bar.draw(cv, area, menus, p.rows(pal), rule, pal)
}

// Key acts on a key press.
//
// While a menu shows, the menu takes every key but the quit keys. The list keys move its cursor,
// enter chooses the entry under it, esc closes it, and the other picker's key opens the other menu.
// Otherwise [ and ] step through the sources, ctrl+s opens the source menu, ctrl+o opens the sort
// menu while it has something to offer, and F turns Favorites only on or off where the tab offers
// it.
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
		p.open(sourcePicker)

		return nil, true
	case keymap.SortMenu:
		if p.sorts == nil {
			return nil, false
		}

		p.OpenSort()

		return nil, true
	case keymap.FavoritesOnly:
		if !p.offersFavorites() {
			return nil, false
		}

		return p.favorites.Toggle(), true
	default:
		return nil, false
	}
}

// Menu reports whether a menu shows.
//
// Returns:
//   - bool: whether the source or the sort menu shows.
func (p *Pickers) Menu() bool {
	return p.bar.showing() != noPicker
}

// OpenSort opens the sort menu on the entry in use, such as once its entries change to what the
// last one chosen lists. A tab with no sort picker opens nothing.
func (p *Pickers) OpenSort() {
	if p.sorts != nil {
		p.open(sortPicker)
	}
}

// Segments returns the pickers in the panel's top border, labeled in a wide panel, with the open
// menu's picker in the accent.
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
	state := noToggle

	switch {
	case !p.offersFavorites():
	case p.favorites.On():
		state = toggleOn
	default:
		state = toggleOff
	}

	return p.bar.Segments(source, order, state, width, pal)
}

// UseFavorites gives the tab the Favorites only filter. Its top border toggles it after the pickers
// while the tab offers it.
//
// Parameters:
//   - favorites: the filter.
func (p *Pickers) UseFavorites(favorites Favorites) {
	p.favorites = favorites
}

// choose acts on an entry chosen in a menu, listing a source or listing in an order.
//
// Parameters:
//   - open: the menu the entry was chosen in.
//   - at: the entry.
//
// Returns:
//   - tea.Cmd: the command the choice starts, or nil.
func (p *Pickers) choose(open which, at int) tea.Cmd {
	if open == sortPicker {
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
	if p.bar.showing() == sortPicker {
		return len(p.sortNames())
	}

	return len(p.sources.Choices())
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
	open := p.bar.showing()

	switch {
	case key == keymap.SortMenu && open == sourcePicker && p.sorts != nil:
		p.open(sortPicker)

		return nil, true
	case key == keymap.SourceMenu && open == sortPicker:
		p.open(sourcePicker)

		return nil, true
	default:
		// The open menu acts on the key.
	}

	at, ok := p.bar.key(key, p.entries())
	if at < 0 {
		return nil, ok
	}

	return p.choose(open, at), true
}

// offersFavorites reports whether the tab offers the favorites toggle now.
//
// Returns:
//   - bool: whether the toggle shows and takes its key and clicks.
func (p *Pickers) offersFavorites() bool {
	return p.favorites != nil && p.favorites.Offered()
}

// open shows a picker's menu with the cursor on the entry in use, which is the listed source or the
// order the tab lists in. A sort menu with nothing to offer does not open.
//
// Parameters:
//   - which: the picker.
func (p *Pickers) open(which which) {
	if which == sortPicker {
		if p.sortNames() != nil {
			p.bar.show(sortPicker, p.sorts.InUse())
		}

		return
	}

	listed := p.sources.Listed()
	at := slices.IndexFunc(p.sources.Choices(), func(choice SourceEntry) bool { return choice.Key == listed })

	p.bar.show(sourcePicker, at)
}

// rows returns the open menu's entries as the menu draws them, which are each source with its
// status and count, or the orders.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []Row: the rows, or nil while no menu shows.
func (p *Pickers) rows(pal *style.Palette) []Row {
	switch p.bar.showing() {
	case sourcePicker:
		choices := p.sources.Choices()
		rows := make([]Row, 0, len(choices))

		for i := range choices {
			rows = append(rows, sourceRow(&choices[i], pal))
		}

		return rows
	case sortPicker:
		return sortRows(p.sortNames(), pal)
	default:
		return nil
	}
}

// sortNames returns the sort menu's entries.
//
// Returns:
//   - []string: the entries, or nil for a tab without a sort menu or while it has nothing to offer.
func (p *Pickers) sortNames() []string {
	if p.sorts == nil {
		return nil
	}

	return p.sorts.Names()
}

// sourceRow returns how a source shows in a source menu away from the cursor, on the menu's
// surface. It has its status mark, its name, and its label, each in its color.
//
// Parameters:
//   - entry: the source's entry.
//   - pal: the styles to draw with.
//
// Returns:
//   - Row: the row's texts and styles.
func sourceRow(entry *SourceEntry, pal *style.Palette) Row {
	return Row{
		Mark:       entry.Mark,
		Name:       entry.Name,
		Label:      entry.Label,
		MarkStyle:  pal.Style(entry.MarkTone, theme.Surface, false),
		NameStyle:  pal.Style(theme.Text, theme.Surface, false),
		LabelStyle: pal.Style(entry.LabelTone, theme.Surface, false),
	}
}

// inMenu reports whether a zone is an entry or the box of the open menu.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: true for the menu's box and its entries.
func inMenu(tag any) bool {
	switch tag.(type) {
	case itemZone, BoxZone:
		return true
	default:
		return false
	}
}
