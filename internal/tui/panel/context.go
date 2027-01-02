// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// selector is a view whose rows the user picks several of. Its menu of the rows picked acts on
// them alone.
type selector interface {
	// Picked returns the rows the user picked, or nil while none is picked.
	Picked() []view.Row
}

// favorAsk is the Favorite entry of a context menu, which marks or unmarks the rows the menu opened
// on.
type favorAsk struct {
	// Rows are the row, or the rows the user picked.
	Rows []view.Row
}

// addToAsk is the Add to playlist… entry of a context menu, which opens the Add to playlist menu
// for the rows the menu opened on.
type addToAsk struct {
	// Rows are the row, or the rows the user picked.
	Rows []view.Row
}

// detailsAsk is the Details… entry of a context menu, which opens the details of the track the menu
// opened on.
type detailsAsk struct {
	// Track is whose details the dialog shows.
	Track catalog.Track
}

// ContextClick opens the context menu of the zone a right click hit, at the pointer.
//
// The view the main panel shows puts its cursor on the row and gives its own entries and the row
// the shared entries act on. On the rows the user picked, the shared entries act on them all. On
// the panel's background the view gives its own menu alone.
//
// Parameters:
//   - tag: the tag of the zone the right click hit, or nil for no zone.
//   - col: the pointer's column.
//   - row: the pointer's row.
//
// Returns:
//   - tea.Cmd: what moving the cursor started, or nil.
func (p *Panel) ContextClick(tag any, col, row int) tea.Cmd {
	p.context.Close()

	part := p.cover.ShownPart()
	if part == nil {
		return nil
	}

	own, cmd, ok := part.Context(tag)
	if !ok {
		return cmd
	}

	// The view's own menu of the panel's background acts on no row.
	if _, background := tag.(view.BackgroundZone); background {
		p.OpenContext(own, nil, pressIn(part), col, row)

		return cmd
	}

	p.OpenContext(own, p.actionRows(), pressIn(part), col, row)

	return cmd
}

// OpenContext opens a context menu at the pointer, titled with what it acts on.
//
// Its owner's entries come first, and then those of the shared keys. Below the rule come the places
// one row goes to and its owner's places. It acts on the rows whatever the cursor later moves to.
// Several rows, such as the tracks the user picked, take Add to playlist… and Favorite alone.
//
// Parameters:
//   - own: the title and the entries of the menu's owner, such as a view.
//   - rows: the rows the shared entries act on, which are one row, the rows the user picked, or
//     none.
//   - press: does what a key does in the menu's owner, wherever the focus is, and reports whether the
//     owner took the key.
//   - col: the pointer's column.
//   - row: the pointer's row.
func (p *Panel) OpenContext(
	own view.ContextMenu, rows []view.Row, press func(key string) (tea.Cmd, bool), col, row int,
) {
	actions, places := own.Entries, own.Places

	switch len(rows) {
	case 0:
		// The owner's menu acts on no row.
	case 1:
		actions, places = append(actions, p.sharedEntries(&rows[0])...), append(p.places(&rows[0]), own.Places...)
	default:
		actions = append(actions, p.pickedEntries(rows)...)
	}

	p.contextPress = press
	p.context.Open(own.Title, actions, places, col, row)
}

// AddClick adds the row a middle click hit to the queue.
//
// The view the main panel shows puts its cursor on the row first. On the rows the user picked, it
// adds them all. A row whose menu has no Add to queue, such as a queue entry, and the panel's
// background take nothing.
//
// Parameters:
//   - tag: the tag of the zone the middle click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: what moving the cursor started, with the add, or nil.
func (p *Panel) AddClick(tag any) tea.Cmd {
	part := p.cover.ShownPart()
	if _, background := tag.(view.BackgroundZone); part == nil || tag == nil || background {
		return nil
	}

	own, cmd, ok := part.Context(tag)
	if !ok {
		return cmd
	}

	for i := range own.Entries {
		if own.Entries[i].Key == keymap.Add {
			return tea.Batch(cmd, p.choose(&own.Entries[i], pressIn(part)))
		}
	}

	return cmd
}

// choose acts on an entry of the context menu.
//
// The shared entries act on their row. Play next goes to the view the menu is the view's own
// entries of, and acts on the row under its cursor. Another entry asks for what it names, or presses
// its key in the menu's owner. A key the owner leaves, such as the refresh key, goes to the TUI.
//
// Parameters:
//   - item: the entry.
//   - press: does what a key does in the menu's owner.
//
// Returns:
//   - tea.Cmd: the command or the ask.
func (p *Panel) choose(item *menu.ContextItem, press func(key string) (tea.Cmd, bool)) tea.Cmd {
	switch chosen := item.Ask.(type) {
	case favorAsk:
		return p.favor(chosen.Rows)
	case addToAsk:
		return p.addTo.Open(chosen.Rows)
	case detailsAsk:
		return ask.Ask(p.details(&chosen.Track))
	case view.PlayNextMsg:
		part := p.cover.ShownPart()
		if part == nil {
			return nil
		}

		cmd, _ := part.Update(chosen)

		return cmd
	case nil:
		if cmd, ok := press(item.Key); ok {
			return cmd
		}

		return ask.Ask(ask.PressMsg{Key: item.Key})
	default:
		return ask.Ask(chosen)
	}
}

// places returns the entries of a context menu that go somewhere from its row on the row's source.
// Those are a track's album and artist, or an album's artist. Each shows where the row has its ref
// and the TUI lists the source.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - []menu.ContextItem: the entries, or none for a row of any other kind.
func (p *Panel) places(row *view.Row) []menu.ContextItem {
	album, ok := rowAlbum(row)
	if !ok || !p.sources.Lists(album.Source) {
		return nil
	}

	var places []menu.ContextItem

	if open, ok := trackAlbum(row); ok {
		places = append(places, menu.ContextItem{Ask: open, Label: caption.GoToAlbumLabel, Key: ""})
	}

	if album.ArtistRef != "" {
		artist := catalog.Artist{Source: album.Source, Ref: album.ArtistRef, Name: album.Artist, Albums: 0}

		places = append(places, menu.ContextItem{
			Ask: view.OpenArtistMsg{Artist: artist}, Label: caption.GoToArtistLabel, Key: "",
		})
	}

	return places
}

// sharedEntries returns the entries every view's context menu gives a row, in this order:
//   - Add to playlist… on a track or an album.
//   - Favorite, or Unfavorite on a favorite, while gofi keeps favorites.
//   - The row's Copy entry.
//   - Details… on a track.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - []menu.ContextItem: the entries, or none for a row with none of them.
func (p *Panel) sharedEntries(row *view.Row) []menu.ContextItem {
	var entries []menu.ContextItem

	if _, ok := rowAlbum(row); ok {
		entries = append(entries, menu.ContextItem{
			Ask: addToAsk{Rows: []view.Row{*row}}, Label: caption.AddToPlaylistLabel, Key: keymap.AddTo,
		})
	}

	if favorite, ok := p.favored(row); ok && p.lookup != nil {
		label := caption.FavoriteLabel
		if favorite {
			label = caption.UnfavoriteLabel
		}

		entries = append(entries, menu.ContextItem{
			Ask: favorAsk{Rows: []view.Row{*row}}, Label: label, Key: keymap.Favorite,
		})
	}

	if copied, ok := row.CopyEntry(); ok {
		entries = append(entries, copied)
	}

	if track, ok := row.Song(); ok {
		entries = append(entries, menu.ContextItem{Ask: detailsAsk{Track: track}, Label: caption.DetailsLabel, Key: ""})
	}

	return entries
}

// pickedEntries returns the shared entries of the rows the user picked, which act on them all:
//   - Add to playlist….
//   - Favorite, or Unfavorite when each row is a favorite, while gofi keeps favorites.
//
// Parameters:
//   - rows: the rows.
//
// Returns:
//   - []menu.ContextItem: the entries.
func (p *Panel) pickedEntries(rows []view.Row) []menu.ContextItem {
	addTo := menu.ContextItem{Ask: addToAsk{Rows: rows}, Label: caption.AddToPlaylistLabel, Key: keymap.AddTo}

	if p.lookup == nil {
		return []menu.ContextItem{addTo}
	}

	label := caption.UnfavoriteLabel

	for i := range rows {
		if favorite, _ := p.favored(&rows[i]); !favorite {
			label = caption.FavoriteLabel

			break
		}
	}

	return []menu.ContextItem{addTo, {Ask: favorAsk{Rows: rows}, Label: label, Key: keymap.Favorite}}
}

// details returns the ask for the details of a track, with its source's name and, for a source that
// keeps files, the track's file.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - ask.DetailsMsg: the ask.
func (p *Panel) details(track *catalog.Track) ask.DetailsMsg {
	file := ""
	if src, ok := p.follower.ByKey(track.Source); ok && src.File != nil {
		file = src.File(track.Ref)
	}

	return ask.DetailsMsg{Source: p.listed.SourceTitle(track.Source), File: file, Track: *track}
}

// favored reports whether a row is a favorite. A row of Favorites is one, and a queue item, a
// track, an album, or an artist is one when the marks say so.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - favorite: whether the row is a favorite.
//   - ok: whether the row is one the favorite key acts on here.
func (p *Panel) favored(row *view.Row) (favorite, ok bool) { //nolint:nonamedreturns // Same-type returns need names.
	switch {
	case row.Favorite != nil:
		return true, true
	case row.Item != nil:
		return p.marks.Queued(row.Item), true
	case row.Kind == favorites.KindTrack && row.Track.Ref != "":
		return p.marks.Track(&row.Track), true
	case row.Kind == favorites.KindAlbum && row.Album.Ref != "":
		return p.marks.Album(&row.Album), true
	case row.Kind == favorites.KindArtist && row.Artist.Ref != "":
		return p.marks.Artist(&row.Artist), true
	default:
		return false, false
	}
}

// pressIn returns the press of a key in a view, for the entries of the context menu the view opens.
//
// Parameters:
//   - part: the view.
//
// Returns:
//   - func(key string) (tea.Cmd, bool): the press, which reports whether the view took the key.
func pressIn(part view.View) func(key string) (tea.Cmd, bool) {
	return func(key string) (tea.Cmd, bool) { return part.Key(key, "") }
}

// trackAlbum returns the ask that opens a track's album with the cursor on the track.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - view.OpenAlbumMsg: the ask.
//   - bool: whether the row is a track with a ref whose album has a title and a ref.
func trackAlbum(row *view.Row) (view.OpenAlbumMsg, bool) {
	track, ok := row.Song()
	if !ok || track.Album == "" || track.AlbumRef == "" {
		return view.OpenAlbumMsg{}, false
	}

	album, _ := rowAlbum(row)

	return view.OpenAlbumMsg{Album: album, Track: track.Ref}, true
}

// rowAlbum returns the album a track's or an album's row belongs to, as far as the row knows it.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - catalog.Album: the album. A track's names its source, its ref, its title, and its artist.
//   - bool: whether the row is a track or an album with a ref, or an album of Favorites.
func rowAlbum(row *view.Row) (catalog.Album, bool) {
	switch {
	case row.Kind == favorites.KindAlbum && row.Favorite != nil:
		return row.Favorite.AsAlbum(), true
	case row.Kind == favorites.KindAlbum && row.Album.Ref != "":
		return row.Album, true
	default:
		track, ok := row.Song()
		if !ok {
			return catalog.Album{}, false
		}

		return catalog.Album{
			Added: time.Time{}, Source: track.Source, Ref: track.AlbumRef, Title: track.Album, SortTitle: "",
			Artist:    track.Artist,
			ArtistRef: track.ArtistRef, Genre: "", Year: track.Year, Tracks: 0, Duration: 0,
		}, true
	}
}
