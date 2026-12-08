// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
)

// shelfMenu is what the sort menu lists: the orders, the source's genres or its decades.
type shelfMenu int

// extra is an entry of the sort menu below its orders.
type extra int

// shelf is the genre or the decade whose albums the Albums view lists, the genres and decades of
// the active source as they last listed, and what the sort menu lists.
type shelf struct {
	// genre is the genre whose albums the view lists, or "" for every genre.
	genre string
	// genres are the active source's genres, as they last listed.
	genres []string
	// decades are the decades the active source's albums come from, newest first, as they last
	// listed.
	decades []int
	// decade is the first year of the decade whose albums the view lists, or 0 for every year.
	decade int
	// menu is what the sort menu lists.
	menu shelfMenu
}

// shelvesMsg delivers the genres or the decades of a source, or why they could not be listed,
// for the sort menu to list.
type shelvesMsg struct {
	// Err is why they could not be listed, or nil.
	Err error
	// Key is the key of the source they were asked of.
	Key string
	// Genres are the genres, for a menu of genres.
	Genres []string
	// Decades are the decades, for a menu of decades.
	Decades []int
	// Gen is the generation they were asked in.
	Gen uint64
	// Menu is the menu they fill.
	Menu shelfMenu
}

// What the sort menu lists.
const (
	// menuOrders lists the orders the source offers, then the extras.
	menuOrders shelfMenu = iota + 1
	// menuGenres lists Any genre, then the source's genres.
	menuGenres
	// menuDecades lists Any decade, then the source's decades.
	menuDecades
)

// The sort menu's entries below its orders, in menu order.
const (
	// extraFavorites lists the favorite albums alone.
	extraFavorites extra = iota + 1
	// extraGenres opens the menu of genres.
	extraGenres
	// extraDecades opens the menu of decades.
	extraDecades
)

// at returns the genre or the decade at an entry of their menu.
//
// Parameters:
//   - entry: the entry, 0 for Any.
//
// Returns:
//   - string: the genre, or "" for Any or a decade.
//   - int: the decade's first year, or 0 for Any or a genre.
//   - bool: whether the menu has the entry.
func (f *shelf) at(entry int) (string, int, bool) {
	switch {
	case entry == 0:
		return "", 0, true
	case f.menu == menuGenres && entry <= len(f.genres):
		return f.genres[entry-1], 0, true
	case f.menu == menuDecades && entry <= len(f.decades):
		return "", f.decades[entry-1], true
	default:
		return "", 0, false
	}
}

// crumb returns what the breadcrumb ends with while the view lists one genre or decade.
//
// Returns:
//   - string: the genre, the decade such as 1990s, or "" while every album lists.
func (f *shelf) crumb() string {
	switch {
	case f.genre != "":
		return f.genre
	case f.decade != 0:
		return caption.Decade(f.decade)
	default:
		return ""
	}
}

// filtered reports whether the view lists one genre or one decade.
//
// Returns:
//   - bool: whether it does.
func (f *shelf) filtered() bool {
	return f.genre != "" || f.decade != 0
}

// inUse returns the entry of the menu of genres or decades the view lists.
//
// Returns:
//   - int: the genre's or the decade's entry, or 0 for Any.
func (f *shelf) inUse() int {
	if f.menu == menuGenres {
		return slices.Index(f.genres, f.genre) + 1
	}

	return slices.Index(f.decades, f.decade) + 1
}

// names returns the entries of the menu of genres or decades: Any genre or Any decade, then each.
//
// Returns:
//   - []string: the entries.
func (f *shelf) names() []string {
	if f.menu == menuGenres {
		return append([]string{caption.AnyGenreLabel}, f.genres...)
	}

	names := make([]string, 0, len(f.decades)+1)

	names = append(names, caption.AnyDecadeLabel)

	for _, decade := range f.decades {
		names = append(names, caption.Decade(decade))
	}

	return names
}

// extras returns the sort menu's entries below its orders, as the view and the active source offer
// them: Favorites only while gofi keeps favorites and every album lists, then Genre… and Decade…
// for a source that lists its albums that way.
//
// Returns:
//   - []extra: the entries, in menu order.
func (s *State) extras() []extra {
	var extras []extra

	if s.favoritesOffered() {
		extras = append(extras, extraFavorites)
	}

	src, ok := s.rt.Lineup.Active()
	if ok && src.Genres != nil {
		extras = append(extras, extraGenres)
	}

	if ok && src.Decades != nil {
		extras = append(extras, extraDecades)
	}

	return extras
}

// settleShelf has the sort menu list the orders again once a menu of genres or decades closes,
// whether by a choice, esc or a click outside it.
func (s *State) settleShelf() {
	if !s.pickers.Menu() {
		s.shelf.menu = menuOrders
	}
}

// askShelves asks the active source for its genres or its decades, which open their menu in the
// sort menu's place once they arrive.
//
// Parameters:
//   - menu: the menu to fill, menuGenres or menuDecades.
//
// Returns:
//   - tea.Cmd: the request, or nil while no source that lists them is active.
func (s *State) askShelves(menu shelfMenu) tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if !ok || (menu == menuGenres && src.Genres == nil) || (menu == menuDecades && src.Decades == nil) {
		return nil
	}

	ctx, gen := s.rt.Lineup.Generation()
	key, genres, decades := src.Key, src.Genres, src.Decades

	return s.rt.Run(func(context.Context) tea.Msg {
		msg := shelvesMsg{Err: nil, Key: key, Genres: nil, Decades: nil, Gen: gen, Menu: menu}

		if menu == menuGenres {
			msg.Genres, msg.Err = genres(ctx)
		} else {
			msg.Decades, msg.Err = decades(ctx)
		}

		if msg.Err != nil {
			msg.Err = fmt.Errorf("list shelves: %w", msg.Err)
		}

		return msg
	})
}

// chooseShelf lists the albums of the genre or the decade chosen in their menu, in place of an
// artist's albums or another genre's or decade's, and the sort menu lists the orders again. The
// first entry, Any, lists every album.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already.
func (s *State) chooseShelf(at int) tea.Cmd {
	genre, decade, ok := s.shelf.at(at)
	if !ok {
		return nil
	}

	s.shelf.menu = menuOrders

	if genre == s.shelf.genre && decade == s.shelf.decade && s.artist.Ref == "" {
		return nil
	}

	s.filter(listedArtist{Ref: "", Name: ""})

	s.shelf.genre, s.shelf.decade = genre, decade

	if s.shelf.filtered() {
		s.order.favorites = false
	}

	return s.listAgain()
}

// landShelves opens the menu of the genres or decades that arrived, in the sort menu's place.
// Those of another source or generation are dropped, and a failure sets the source's status.
//
// Parameters:
//   - msg: the genres or decades, or why they could not be listed.
func (s *State) landShelves(msg *shelvesMsg) {
	s.rt.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	src, ok := s.rt.Lineup.Active()
	_, gen := s.rt.Lineup.Generation()

	if msg.Err != nil || !ok || src.Key != msg.Key || gen != msg.Gen {
		return
	}

	if msg.Menu == menuGenres {
		s.shelf.genres = msg.Genres
	} else {
		s.shelf.decades = msg.Decades
	}

	s.shelf.menu = msg.Menu
	s.pickers.OpenSort()
}
